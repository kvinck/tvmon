// Package web serves the JSON API and the embedded single-page UI.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"tvmon/internal/analysis"
	"tvmon/internal/hdhr"
	"tvmon/internal/monitor"
	"tvmon/internal/store"
	"tvmon/internal/watch"
)

// The Vite build writes the single-page app into dist/app; see vite.config.js.
//
//go:embed all:dist
var distFS embed.FS

type server struct {
	dev   *hdhr.Device
	store *store.Store
	mon   *monitor.Monitor
	watch *watch.Manager
	// fccMu allows one FCC download at a time.
	fccMu sync.Mutex
}

func Handler(dev *hdhr.Device, st *store.Store, mon *monitor.Monitor, wm *watch.Manager) http.Handler {
	s := &server{dev: dev, store: st, mon: mon, watch: wm}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/device", s.device)
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("GET /api/tuners", s.tuners)
	mux.HandleFunc("GET /api/stations", s.stations)
	mux.HandleFunc("GET /api/stations/{freq}/samples", s.samples)
	mux.HandleFunc("DELETE /api/stations/{freq}", s.deleteStation)
	mux.HandleFunc("GET /api/stations/{freq}/capture", s.capture)
	mux.HandleFunc("GET /api/stations/{freq}/signaling", s.signaling)
	mux.HandleFunc("POST /api/stations/{freq}/signaling", s.refreshSignaling)
	mux.HandleFunc("GET /api/stations/{freq}/transport", s.transport)
	mux.HandleFunc("POST /api/stations/{freq}/transport", s.transport)
	mux.HandleFunc("GET /api/lineup", s.lineup)
	mux.HandleFunc("GET /api/scan", s.latestScan)
	mux.HandleFunc("POST /api/scan", s.requestScan)
	mux.HandleFunc("POST /api/survey", s.requestSurvey)
	mux.HandleFunc("GET /api/aim", s.aim)
	mux.HandleFunc("POST /api/aim", s.startAim)
	mux.HandleFunc("DELETE /api/aim", s.stopAim)
	mux.HandleFunc("GET /api/watch", s.watchState)
	mux.HandleFunc("POST /api/watch", s.startWatch)
	mux.HandleFunc("DELETE /api/watch", s.stopWatch)
	mux.HandleFunc("GET /api/watch/hls/{file}", s.watchFile)
	mux.HandleFunc("GET /api/map", s.geoMap)
	mux.HandleFunc("PUT /api/receiver", s.setReceiver)
	mux.HandleFunc("POST /api/fcc", s.downloadFCC)

	app, err := fs.Sub(distFS, "dist/app")
	if err != nil {
		panic(err) // the embedded directory is fixed at build time
	}
	if _, err := fs.Stat(app, "index.html"); err != nil {
		slog.Warn("frontend not built into this binary; run npm run build before go build")
	}
	mux.Handle("GET /", spaHandler(app))
	return mux
}

// spaHandler serves the built frontend's files and answers every other path
// with index.html, so that client-side routes such as /scan load the app on
// a refresh or a direct link.
func spaHandler(app fs.FS) http.Handler {
	files := http.FileServerFS(app)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if info, err := fs.Stat(app, name); err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}
		http.ServeFileFS(w, r, app, "index.html")
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "err", err)
	}
}

func writeError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (s *server) device(w http.ResponseWriter, r *http.Request) {
	d, err := s.dev.Discover(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, d)
}

func (s *server) status(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.mon.Status()) }

type tunerView struct {
	Tuner  int               `json:"tuner"`
	ATSC3  bool              `json:"atsc3"`
	Status *hdhr.TunerStatus `json:"status"`
	// VChannel is the virtual channel a client requested, or "none".
	VChannel string `json:"vchannel"`
	// Target is where the tuner streams to, which identifies the client.
	Target string `json:"target"`
	// Holder is what this application uses the tuner for, or "".
	Holder string `json:"holder"`
	Error  string `json:"error,omitempty"`
}

func (s *server) tuners(w http.ResponseWriter, r *http.Request) {
	views := []tunerView{}
	for t := range s.mon.Status().TunerCount {
		v := tunerView{Tuner: t, ATSC3: s.mon.ATSC3Capable(t), Holder: s.mon.Holder(t)}
		st, err := s.dev.TunerStatus(t)
		if err == nil {
			v.Status = &st
			v.VChannel, err = s.dev.Get(hdhr.TunerItem(t, "vchannel"))
		}
		if err == nil {
			v.Target, err = s.dev.Get(hdhr.TunerItem(t, "target"))
		}
		if err != nil {
			v.Error = err.Error()
		}
		views = append(views, v)
	}
	writeJSON(w, views)
}

type sampleView struct {
	store.Sample
	Health analysis.Health `json:"health"`
}

func viewSample(smp store.Sample) sampleView {
	return sampleView{Sample: smp, Health: analysis.SampleHealth(smp)}
}

type stationView struct {
	store.Transmitter
	// L1 is the decoded ATSC 3.0 L1-Basic signaling; nil for ATSC 1.0.
	L1 *hdhr.L1Basic `json:"l1"`
	// Latest is the most recent sample in the last 24 hours, if any.
	Latest *sampleView      `json:"latest"`
	Day    analysis.Summary `json:"day"`
	// PLPGroups are the PLP selections that can be decoded together, from
	// the latest sample; empty for ATSC 1.0 or when nothing was sampled.
	PLPGroups [][]int `json:"plpGroups"`
}

func (s *server) stations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	txs, err := s.store.Transmitters(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	samples, err := s.store.Samples(ctx, 0, time.Now().Add(-24*time.Hour))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	byFreq := map[int64][]store.Sample{}
	for _, smp := range samples {
		byFreq[smp.FreqHz] = append(byFreq[smp.FreqHz], smp)
	}

	views := []stationView{}
	for _, tx := range txs {
		v := stationView{Transmitter: tx, Day: analysis.Summarize(byFreq[tx.FreqHz]), PLPGroups: [][]int{}}
		if tx.L1Detail != "" {
			if l1, err := hdhr.DecodeL1Detail(tx.L1Detail); err == nil {
				v.L1 = &l1
			} else {
				slog.Warn("decode L1", "rf", tx.RFChannel, "err", err)
			}
		}
		if smps := byFreq[tx.FreqHz]; len(smps) > 0 {
			latest := viewSample(smps[len(smps)-1])
			v.Latest = &latest
			if groups := monitor.PLPGroups(latest.PLPs); len(groups) > 0 {
				v.PLPGroups = groups
			}
		}
		views = append(views, v)
	}
	writeJSON(w, views)
}

func freqParam(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("freq"), 10, 64)
}

func (s *server) samples(w http.ResponseWriter, r *http.Request) {
	freq, err := freqParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	hours := 24
	if h := r.URL.Query().Get("hours"); h != "" {
		hours, err = strconv.Atoi(h)
		if err != nil || hours < 1 || hours > 24*90 {
			writeError(w, http.StatusBadRequest, errors.New("hours must be 1-2160"))
			return
		}
	}
	samples, err := s.store.Samples(r.Context(), freq, time.Now().Add(-time.Duration(hours)*time.Hour))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	views := make([]sampleView, len(samples))
	for i, smp := range samples {
		views[i] = viewSample(smp)
	}
	writeJSON(w, struct {
		Samples []sampleView     `json:"samples"`
		Summary analysis.Summary `json:"summary"`
	}{views, analysis.Summarize(samples)})
}

func (s *server) deleteStation(w http.ResponseWriter, r *http.Request) {
	freq, err := freqParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.DeleteTransmitter(r.Context(), freq); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.mon.ForgetSignaling(freq)
	s.mon.ForgetTransport(freq)
	w.WriteHeader(http.StatusNoContent)
}

type lineupView struct {
	hdhr.LineupEntry
	// FreqHz, RFChannel and Standard are nil when no scanned transmitter
	// carries this virtual channel.
	FreqHz    *int64         `json:"freqHz"`
	RFChannel *int           `json:"rfChannel"`
	Standard  *hdhr.Standard `json:"standard"`
}

func (s *server) lineup(w http.ResponseWriter, r *http.Request) {
	entries, err := s.dev.Lineup(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	txs, err := s.store.Transmitters(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	byVChannel := map[string]store.Transmitter{}
	for _, tx := range txs {
		for _, svc := range tx.Services {
			byVChannel[svc.VChannel] = tx
		}
	}
	views := make([]lineupView, len(entries))
	for i, e := range entries {
		views[i] = lineupView{LineupEntry: e}
		if tx, ok := byVChannel[e.GuideNumber]; ok {
			views[i].FreqHz, views[i].RFChannel, views[i].Standard = &tx.FreqHz, &tx.RFChannel, &tx.Standard
		}
	}
	writeJSON(w, views)
}

func (s *server) latestScan(w http.ResponseWriter, r *http.Request) {
	scan, err := s.store.LatestScan(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, scan)
}

func (s *server) requestScan(w http.ResponseWriter, r *http.Request) {
	if !s.mon.RequestScan() {
		writeError(w, http.StatusConflict, errors.New("a band scan is already queued"))
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *server) requestSurvey(w http.ResponseWriter, r *http.Request) {
	if !s.mon.RequestSurvey() {
		writeError(w, http.StatusConflict, errors.New("a survey is already queued"))
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (s *server) aim(w http.ResponseWriter, r *http.Request) { writeJSON(w, s.mon.Aim()) }

func (s *server) startAim(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FreqHz int64 `json:"freqHz"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tx, ok := s.transmitter(w, r, req.FreqHz)
	if !ok {
		return
	}
	err := s.mon.StartAim(r.Context(), tx.Standard, tx.FreqHz)
	switch {
	case errors.Is(err, monitor.ErrNoTuner):
		writeError(w, http.StatusConflict, err)
	case err != nil:
		writeError(w, http.StatusBadGateway, err)
	default:
		writeJSON(w, s.mon.Aim())
	}
}

func (s *server) stopAim(w http.ResponseWriter, r *http.Request) {
	s.mon.StopAim()
	w.WriteHeader(http.StatusNoContent)
}
