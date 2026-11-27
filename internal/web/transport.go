package web

import (
	"errors"
	"net/http"

	"tvmon/internal/hdhr"
	"tvmon/internal/monitor"
)

func (s *server) transport(w http.ResponseWriter, r *http.Request) {
	freq, err := freqParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tx, ok := s.transmitter(w, r, freq)
	if !ok {
		return
	}
	if tx.Standard != hdhr.ATSC1 {
		writeError(w, http.StatusBadRequest, errors.New("transport stream capture is only available for ATSC 1.0"))
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		writeJSON(w, s.mon.Transport(freq))
		return
	}

	snapshot, err := s.mon.RefreshTransport(r.Context(), freq)
	switch {
	case errors.Is(err, monitor.ErrNoTuner), errors.Is(err, monitor.ErrTransportBusy):
		writeError(w, http.StatusConflict, err)
	case err != nil:
		writeError(w, http.StatusBadGateway, err)
	default:
		writeJSON(w, snapshot)
	}
}
