package web

import (
	"errors"
	"net/http"
	"time"

	"tvmon/internal/hdhr"
	"tvmon/internal/monitor"
)

func (s *server) signaling(w http.ResponseWriter, r *http.Request) {
	freq, err := freqParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.mon.Signaling(freq))
}

// refreshSignaling reads a transmitter's signaling now, which takes a few
// seconds per PLP selection, and returns the new snapshot.
func (s *server) refreshSignaling(w http.ResponseWriter, r *http.Request) {
	freq, err := freqParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tx, ok := s.transmitter(w, r, freq)
	if !ok {
		return
	}
	if tx.Standard != hdhr.ATSC3 {
		writeError(w, http.StatusBadRequest, errors.New("signaling is only available for ATSC 3.0"))
		return
	}
	samples, err := s.store.Samples(r.Context(), freq, time.Now().Add(-24*time.Hour))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	var plps []hdhr.PLP
	if len(samples) > 0 {
		plps = samples[len(samples)-1].PLPs
	}
	snap, err := s.mon.RefreshSignaling(r.Context(), freq, plps)
	switch {
	case errors.Is(err, monitor.ErrSignalingBusy), errors.Is(err, monitor.ErrNoTuner):
		writeError(w, http.StatusConflict, err)
	case err != nil:
		writeError(w, http.StatusBadGateway, err)
	default:
		writeJSON(w, snap)
	}
}
