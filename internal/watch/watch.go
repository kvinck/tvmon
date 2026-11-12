// Package watch transcodes one live channel at a time into HLS so it can
// be watched in a browser.
package watch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"tvmon/internal/hdhr"
)

// ErrUnavailable means ffmpeg could not be found.
var ErrUnavailable = errors.New("ffmpeg is not installed on the server")

// idleTimeout stops a session nobody is fetching, such as after its browser
// tab is closed, so it does not hold a tuner indefinitely.
const idleTimeout = 30 * time.Second

const playlist = "index.m3u8"

// fileName matches the files ffmpeg writes for a session.
var fileName = regexp.MustCompile(`^(index\.m3u8|seg[0-9]+\.ts)$`)

// Opener opens a tuner's MPEG-TS stream of a virtual channel for as long as
// ctx lasts.
type Opener func(ctx context.Context) (io.ReadCloser, error)

// Session describes the channel being watched.
type Session struct {
	VChannel string        `json:"vchannel"`
	Name     string        `json:"name"`
	Standard hdhr.Standard `json:"standard"`
	// Audio is false for ATSC 3.0 when ffmpeg cannot decode AC-4.
	Audio   bool      `json:"audio"`
	Started time.Time `json:"started"`
	// Ready means the first segments exist and the playlist can be loaded.
	Ready bool `json:"ready"`
}

// State is what the browser needs to offer and play a channel.
type State struct {
	// Available is false when ffmpeg is missing.
	Available bool `json:"available"`
	// AC4 reports whether ffmpeg decodes ATSC 3.0 audio.
	AC4     bool     `json:"ac4"`
	Session *Session `json:"session"`
	// Error is why the last session ended on its own, or "".
	Error string `json:"error"`
}

type session struct {
	info   Session
	dir    string
	cancel context.CancelFunc
	done   chan struct{}
	// lastAccess is guarded by Manager.mu.
	lastAccess time.Time
}

// Manager runs at most one transcoding session.
type Manager struct {
	ffmpeg string
	ac4    bool

	// startMu serializes Start and Stop so sessions never overlap.
	startMu sync.Mutex
	mu      sync.Mutex
	current *session
	lastErr string
}

// New finds ffmpeg and whether it can decode AC-4 audio. A missing ffmpeg
// leaves watching unavailable rather than failing.
func New(ctx context.Context, ffmpeg string) *Manager {
	path, err := exec.LookPath(ffmpeg)
	if err != nil {
		slog.Warn("watching in the browser is unavailable", "ffmpeg", ffmpeg, "err", err)
		return &Manager{}
	}
	out, err := exec.CommandContext(ctx, path, "-hide_banner", "-decoders").Output()
	if err != nil {
		slog.Warn("watching in the browser is unavailable", "ffmpeg", path, "err", err)
		return &Manager{}
	}
	m := &Manager{ffmpeg: path, ac4: hasDecoder(out, "ac4")}
	slog.Info("watching in the browser is available", "ffmpeg", path, "ac4", m.ac4)
	return m
}

// hasDecoder reports whether ffmpeg's -decoders listing names a decoder,
// whose lines look like " A....D ac3    ATSC A/52A (AC-3)".
func hasDecoder(listing []byte, name string) bool {
	for line := range strings.Lines(string(listing)) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == name {
			return true
		}
	}
	return false
}

// State returns the current session, if any.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := State{Available: m.ffmpeg != "", AC4: m.ac4, Error: m.lastErr}
	if s := m.current; s != nil {
		info := s.info
		_, err := os.Stat(filepath.Join(s.dir, playlist))
		info.Ready = err == nil
		st.Session = &info
	}
	return st
}

// Start replaces any current session with one for info's channel, reading
// it through open.
func (m *Manager) Start(info Session, open Opener) (Session, error) {
	if m.ffmpeg == "" {
		return Session{}, ErrUnavailable
	}
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.stop()

	info.Audio = info.Standard == hdhr.ATSC1 || m.ac4
	info.Started = time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	stream, err := open(ctx)
	if err != nil {
		cancel()
		return Session{}, err
	}
	dir, err := os.MkdirTemp("", "tvmon-watch-")
	if err != nil {
		stream.Close()
		cancel()
		return Session{}, err
	}
	var stderr tailBuffer
	cmd := exec.CommandContext(ctx, m.ffmpeg, ffmpegArgs(dir, info.Audio)...)
	cmd.Stdin = stream
	cmd.Stderr = &stderr
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		stream.Close()
		os.RemoveAll(dir)
		cancel()
		return Session{}, err
	}

	// ffmpeg's stdin is fed by a goroutine blocked reading the stream, which
	// only closing the stream interrupts.
	context.AfterFunc(ctx, func() { stream.Close() })

	s := &session{info: info, dir: dir, cancel: cancel, done: make(chan struct{}), lastAccess: time.Now()}
	m.mu.Lock()
	m.current = s
	m.lastErr = ""
	m.mu.Unlock()

	go func() {
		err := cmd.Wait()
		stream.Close()
		os.RemoveAll(dir)
		m.mu.Lock()
		if m.current == s {
			m.current = nil
		}
		if ctx.Err() == nil {
			m.lastErr = exitReason(err, stderr.String())
			slog.Warn("watch session ended", "vchannel", info.VChannel, "reason", m.lastErr)
		}
		m.mu.Unlock()
		cancel()
		close(s.done)
	}()
	go m.stopWhenIdle(s)
	return info, nil
}

// Stop ends the current session, if any, and waits for its tuner to be
// released.
func (m *Manager) Stop() {
	m.startMu.Lock()
	defer m.startMu.Unlock()
	m.stop()
}

func (m *Manager) stop() {
	m.mu.Lock()
	s := m.current
	m.current = nil
	m.mu.Unlock()
	if s != nil {
		s.cancel()
		<-s.done
	}
}

func (m *Manager) stopWhenIdle(s *session) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-tick.C:
		}
		m.mu.Lock()
		idle := m.current == s && time.Since(s.lastAccess) > idleTimeout
		m.mu.Unlock()
		if idle {
			slog.Info("stopping idle watch session", "vchannel", s.info.VChannel)
			m.startMu.Lock()
			m.mu.Lock()
			still := m.current == s
			m.mu.Unlock()
			if still {
				m.stop()
			}
			m.startMu.Unlock()
			return
		}
	}
}

// File returns the path of one of the current session's HLS files and
// counts as activity that keeps the session running. ok is false for any
// name ffmpeg does not write, or when nothing is being watched.
func (m *Manager) File(name string) (path string, ok bool) {
	if !fileName.MatchString(name) {
		return "", false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil {
		return "", false
	}
	m.current.lastAccess = time.Now()
	return filepath.Join(m.current.dir, name), true
}

// ffmpegArgs transcodes MPEG-TS from stdin into a short rolling HLS
// playlist. The output is a 480p preview: interlaced 1080i is
// deinterlaced, 10-bit HEVC is converted to 8-bit H.264 that every browser
// plays, and audio is downmixed to stereo AAC.
func ffmpegArgs(dir string, audio bool) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-nostdin",
		// ffmpeg's default probing waits out its limits on streams it cannot
		// decode, such as AC-4, delaying playback by about 15 seconds; a
		// second of input is enough to find the video and AC-3 streams.
		"-probesize", "1000000", "-analyzeduration", "1000000",
		"-fflags", "+genpts", "-i", "pipe:0",
		"-map", "0:v:0",
	}
	if audio {
		args = append(args, "-map", "0:a:0", "-c:a", "aac", "-ac", "2", "-b:a", "128k")
	} else {
		args = append(args, "-an")
	}
	return append(args,
		"-sn", "-dn",
		"-vf", "yadif=deint=interlaced,scale=-2:480,setsar=1,format=yuv420p",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
		"-force_key_frames", "expr:gte(t,n_forced*2)",
		"-f", "hls", "-hls_time", "2", "-hls_list_size", "6",
		"-hls_flags", "delete_segments+independent_segments",
		"-hls_segment_filename", filepath.Join(dir, "seg%05d.ts"),
		filepath.Join(dir, playlist),
	)
}

func exitReason(err error, stderr string) string {
	msg := strings.TrimSpace(stderr)
	if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
		msg = msg[i+1:]
	}
	switch {
	case err == nil:
		return "the channel's stream ended"
	case msg != "":
		return fmt.Sprintf("ffmpeg: %s", msg)
	default:
		return fmt.Sprintf("ffmpeg: %v", err)
	}
}

// tailBuffer keeps the last few kilobytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

const tailSize = 4096

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(p)
	if extra := t.buf.Len() - tailSize; extra > 0 {
		t.buf.Next(extra)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}
