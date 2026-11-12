package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"tvmon/internal/monitor"
	"tvmon/internal/watch"
)

func (s *server) watchState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.watch.State())
}

// startWatch tunes a virtual channel from a scanned transmitter and starts
// transcoding it, replacing whatever was being watched.
func (s *server) startWatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VChannel string `json:"vchannel"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	txs, err := s.store.Transmitters(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	var info *watch.Session
	for _, tx := range txs {
		for _, svc := range tx.Services {
			if svc.VChannel == req.VChannel {
				info = &watch.Session{VChannel: svc.VChannel, Name: svc.Name, Standard: tx.Standard}
			}
		}
	}
	if info == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("channel %q is not carried by a scanned transmitter", req.VChannel))
		return
	}
	// The stream outlives this request, so it is tied to the session instead.
	open := func(ctx context.Context) (io.ReadCloser, error) {
		return s.mon.OpenStream(ctx, info.Standard, "watch", "v"+info.VChannel, nil)
	}
	_, err = s.watch.Start(*info, open)
	switch {
	case errors.Is(err, watch.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, err)
	case errors.Is(err, monitor.ErrNoTuner):
		writeError(w, http.StatusConflict, err)
	case err != nil:
		writeError(w, http.StatusBadGateway, err)
	default:
		writeJSON(w, s.watch.State())
	}
}

func (s *server) stopWatch(w http.ResponseWriter, r *http.Request) {
	s.watch.Stop()
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) watchFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	path, ok := s.watch.File(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// Set explicitly because system MIME tables map .ts to TypeScript.
	contentType := "video/mp2t"
	if filepath.Ext(name) == ".m3u8" {
		contentType = "application/vnd.apple.mpegurl"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, path)
}
