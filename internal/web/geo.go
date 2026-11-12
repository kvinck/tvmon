package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"tvmon/internal/fcc"
	"tvmon/internal/hdhr"
	"tvmon/internal/store"
)

type siteView struct {
	fcc.Site
	// DistanceKm and BearingDeg are from the receiver; nil until its
	// location is set.
	DistanceKm *float64 `json:"distanceKm"`
	BearingDeg *float64 `json:"bearingDeg"`
}

type mapTransmitter struct {
	FreqHz int64 `json:"freqHz"`
	// Sites are the matched FCC facility's transmitting antennas; empty
	// when no facility matched.
	Sites []siteView `json:"sites"`
}

type mapView struct {
	Receiver     *fcc.Point       `json:"receiver"`
	FCC          *store.FCCExport `json:"fcc"`
	Transmitters []mapTransmitter `json:"transmitters"`
}

// geoMap matches each transmitter to its FCC facility and places it
// relative to the receiver.
func (s *server) geoMap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	receiver, err := s.store.Receiver(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	export, err := s.store.FCCExport(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	txs, err := s.store.Transmitters(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	channels := make([]int, len(txs))
	for i, tx := range txs {
		channels[i] = tx.RFChannel
	}
	sites, err := s.store.FCCSites(ctx, channels)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	view := mapView{Receiver: receiver, FCC: export, Transmitters: []mapTransmitter{}}
	for _, tx := range txs {
		rx := fcc.Received{RFChannel: tx.RFChannel, ATSC3: tx.Standard == hdhr.ATSC3}
		if !rx.ATSC3 {
			rx.TSID = tx.TSID
		}
		mt := mapTransmitter{FreqHz: tx.FreqHz, Sites: []siteView{}}
		for _, site := range fcc.Match(sites, rx, receiver) {
			sv := siteView{Site: site}
			if receiver != nil {
				km, deg := fcc.DistanceKm(*receiver, site.Point), fcc.BearingDeg(*receiver, site.Point)
				sv.DistanceKm, sv.BearingDeg = &km, &deg
			}
			mt.Sites = append(mt.Sites, sv)
		}
		view.Transmitters = append(view.Transmitters, mt)
	}
	writeJSON(w, view)
}

func (s *server) setReceiver(w http.ResponseWriter, r *http.Request) {
	var p fcc.Point
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if p.Lat < -90 || p.Lat > 90 || p.Lon < -180 || p.Lon > 180 {
		writeError(w, http.StatusBadRequest, errors.New("latitude must be within ±90 and longitude within ±180"))
		return
	}
	if err := s.store.SetReceiver(r.Context(), p); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fccDownloadTimeout bounds a download of about 70 MB plus parsing.
const fccDownloadTimeout = 10 * time.Minute

// downloadFCC replaces the stored FCC sites with the latest LMS export.
func (s *server) downloadFCC(w http.ResponseWriter, r *http.Request) {
	if !s.fccMu.TryLock() {
		writeError(w, http.StatusConflict, errors.New("FCC data is already being downloaded"))
		return
	}
	defer s.fccMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), fccDownloadTimeout)
	defer cancel()
	dump, err := fcc.Download(ctx, http.DefaultClient)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if err := s.store.ReplaceFCCSites(ctx, dump, time.Now()); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	export, err := s.store.FCCExport(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, export)
}
