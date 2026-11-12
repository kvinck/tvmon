package web

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tvmon/internal/hdhr"
	"tvmon/internal/monitor"
	"tvmon/internal/store"
)

// captureFormats are the DEV firmware's packet capture formats.
var captureFormats = map[string]string{"alp-pcap": "alp", "ipv4-pcap": "ipv4"}

const maxCaptureSeconds = 300

// capture streams a packet capture of an ATSC 3.0 transmitter from the
// device straight to the client as a PCAP download.
func (s *server) capture(w http.ResponseWriter, r *http.Request) {
	freq, err := freqParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	q := r.URL.Query()
	format := q.Get("format")
	suffix, ok := captureFormats[format]
	if !ok {
		writeError(w, http.StatusBadRequest, errors.New("format must be alp-pcap or ipv4-pcap"))
		return
	}
	seconds, err := strconv.Atoi(q.Get("seconds"))
	if err != nil || seconds < 1 || seconds > maxCaptureSeconds {
		writeError(w, http.StatusBadRequest, fmt.Errorf("seconds must be 1-%d", maxCaptureSeconds))
		return
	}
	plps, err := parsePLPs(q.Get("plps"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tx, ok := s.transmitter(w, r, freq)
	if !ok {
		return
	}
	if tx.Standard != hdhr.ATSC3 {
		writeError(w, http.StatusBadRequest, errors.New("packet captures are only available for ATSC 3.0"))
		return
	}

	query := url.Values{"format": {format}, "duration": {strconv.Itoa(seconds)}}
	stream, err := s.mon.OpenStream(r.Context(), hdhr.ATSC3, "capture", hdhr.CaptureResource(freq, plps), query)
	if errors.Is(err, monitor.ErrNoTuner) {
		writeError(w, http.StatusConflict, errors.New("no idle ATSC 3.0 tuner; try again when a survey or aim session finishes"))
		return
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	defer stream.Close()

	w.Header().Set("Content-Type", stream.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, captureName(tx, plps, suffix, time.Now())))
	if _, err := io.Copy(w, stream); err != nil && r.Context().Err() == nil {
		slog.Warn("capture stream", "rf", tx.RFChannel, "err", err)
	}
}

// parsePLPs reads a comma-separated PLP list such as "0,1"; empty means the
// device's default PLP.
func parsePLPs(v string) ([]int, error) {
	if v == "" {
		return nil, nil
	}
	var plps []int
	for f := range strings.SplitSeq(v, ",") {
		id, err := strconv.Atoi(f)
		if err != nil || id < 0 || id > 63 {
			return nil, fmt.Errorf("invalid PLP %q", f)
		}
		plps = append(plps, id)
	}
	return plps, nil
}

func captureName(tx store.Transmitter, plps []int, format string, at time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "rf%d", tx.RFChannel)
	if tx.TSID != nil {
		fmt.Fprintf(&b, "-bsid%04x", *tx.TSID)
	}
	b.WriteString("-")
	if len(plps) == 0 {
		b.WriteString("default")
	}
	for _, id := range plps {
		fmt.Fprintf(&b, "p%d", id)
	}
	fmt.Fprintf(&b, "-%s-%s.pcap", at.Format("20060102T150405"), format)
	return b.String()
}

// transmitter looks up a known transmitter, writing an error response and
// reporting false when it cannot be found.
func (s *server) transmitter(w http.ResponseWriter, r *http.Request, freq int64) (store.Transmitter, bool) {
	txs, err := s.store.Transmitters(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return store.Transmitter{}, false
	}
	for _, tx := range txs {
		if tx.FreqHz == freq {
			return tx, true
		}
	}
	writeError(w, http.StatusNotFound, errors.New("unknown transmitter"))
	return store.Transmitter{}, false
}
