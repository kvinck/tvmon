package watch

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tvmon/internal/hdhr"
)

// fakeFFmpeg writes a script that writes a playlist and reads its input
// until EOF, standing in for ffmpeg's lifetime and output.
func fakeFFmpeg(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ffmpeg")
	script := "#!/bin/sh\nfor last; do :; done\ntouch \"$last\"\nexec cat >/dev/null\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// stream is a tuner stream that records when it is released.
type stream struct {
	io.Reader
	closed atomic.Bool
}

func (s *stream) Close() error {
	s.closed.Store(true)
	if c, ok := s.Reader.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStopReleasesTheTunerStream(t *testing.T) {
	m := &Manager{ffmpeg: fakeFFmpeg(t)}
	pr, pw := io.Pipe()
	defer pw.Close()
	s := &stream{Reader: pr}
	_, err := m.Start(Session{VChannel: "145.1", Standard: hdhr.ATSC3}, func(context.Context) (io.ReadCloser, error) {
		return s, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the playlist", func() bool {
		st := m.State()
		return st.Session != nil && st.Session.Ready
	})
	path, ok := m.File("index.m3u8")
	if !ok {
		t.Fatal("playlist not served")
	}

	m.Stop()
	if !s.closed.Load() {
		t.Error("tuner stream still open after Stop")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("session directory not removed: %v", err)
	}
	if st := m.State(); st.Session != nil || st.Error != "" {
		t.Errorf("state after Stop = %+v, want no session or error", st)
	}
}

func TestStreamEndReleasesTheTunerAndReportsWhy(t *testing.T) {
	m := &Manager{ffmpeg: fakeFFmpeg(t)}
	s := &stream{Reader: strings.NewReader("")}
	_, err := m.Start(Session{VChannel: "2.1", Standard: hdhr.ATSC1}, func(context.Context) (io.ReadCloser, error) {
		return s, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the session to end", func() bool { return m.State().Session == nil })
	if !s.closed.Load() {
		t.Error("tuner stream still open after the session ended")
	}
	if got := m.State().Error; got == "" {
		t.Error("no reason given for the session ending")
	}
}

func TestFileServesOnlySessionFiles(t *testing.T) {
	dir := t.TempDir()
	m := &Manager{}
	if _, ok := m.File("index.m3u8"); ok {
		t.Error("served a file with no session")
	}
	m.current = &session{dir: dir}
	for _, name := range []string{"index.m3u8", "seg00042.ts"} {
		path, ok := m.File(name)
		if !ok || filepath.Dir(path) != dir {
			t.Errorf("File(%q) = %q, %v; want a file in the session directory", name, path, ok)
		}
	}
	for _, name := range []string{"../index.m3u8", "..", "seg1.ts/../../x", "other.txt", ""} {
		if _, ok := m.File(name); ok {
			t.Errorf("File(%q) served", name)
		}
	}
}
