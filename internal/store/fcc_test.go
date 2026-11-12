package store

import (
	"context"
	"testing"
	"time"

	"tvmon/internal/fcc"
)

func TestFCCSitesReplaceAndRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := openTemp(t)

	erp, haat, tsid := 750.0, 372.8, 1409
	old := fcc.Dump{Date: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Sites: []fcc.Site{
		{FacilityID: 99, Callsign: "WOLD", Service: "DTV", Channel: 25},
	}}
	if err := st.ReplaceFCCSites(ctx, old, time.Now()); err != nil {
		t.Fatal(err)
	}
	dump := fcc.Dump{Date: time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC), Sites: []fcc.Site{
		{FacilityID: 7933, Callsign: "WNUV", Service: "DTV", Channel: 25, TSID: &tsid, ATSC3: true,
			Point: fcc.Point{Lat: 39.336, Lon: -76.649}, ERPkW: &erp, HAATm: &haat},
		// Unlisted ERP, HAAT and TSID must come back as unknown, not zero.
		{FacilityID: 168063, Callsign: "WIAV-CD", Service: "DCA", Channel: 25, Point: fcc.Point{Lat: 38.94, Lon: -77.08}},
		{FacilityID: 1, Callsign: "OTHER", Service: "DTV", Channel: 30},
	}}
	if err := st.ReplaceFCCSites(ctx, dump, time.Now()); err != nil {
		t.Fatal(err)
	}

	sites, err := st.FCCSites(ctx, []int{25})
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 2 {
		t.Fatalf("got %d sites on RF 25, want the 2 from the latest export: %+v", len(sites), sites)
	}
	byCall := map[string]fcc.Site{}
	for _, s := range sites {
		byCall[s.Callsign] = s
	}
	w := byCall["WNUV"]
	if w.TSID == nil || *w.TSID != tsid || w.ERPkW == nil || *w.ERPkW != erp || w.HAATm == nil || *w.HAATm != haat || !w.ATSC3 || w.Point.Lon != -76.649 {
		t.Errorf("WNUV = %+v", w)
	}
	if c := byCall["WIAV-CD"]; c.TSID != nil || c.ERPkW != nil || c.HAATm != nil {
		t.Errorf("WIAV-CD unknowns came back as values: %+v", c)
	}
	exp, err := st.FCCExport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if exp == nil || !exp.Dated.Equal(dump.Date) || exp.Sites != 3 {
		t.Errorf("export = %+v, want dated %v with 3 sites", exp, dump.Date)
	}
}
