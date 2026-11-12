package fcc

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// table builds an LMS .dat file: a header and records ending in "|^|".
func table(header string, rows ...string) *strings.Reader {
	var b strings.Builder
	for _, line := range append([]string{header}, rows...) {
		b.WriteString(line)
		b.WriteString("|^|\n")
	}
	return strings.NewReader(b.String())
}

func TestParseJoinsLicensedTVSites(t *testing.T) {
	facility := table("active_ind|atsc3_ind|callsign|channel|community_served_city|community_served_state|facility_id|facility_status|latest_filing_version_id|service_code|tsid_dtv",
		"Y|Y|WNUV|25|BALTIMORE|MD|7933|LICEN|lic-wnuv|DTV|1409",
		"Y||WXXX-FM|0|BALTIMORE|MD|1|LICEN|lic-fm|FM|",
		"Y||WCP|30|BALTIMORE|MD|2|CP|lic-cp|DTV|1500",
	)
	location := table("aloc_aapp_application_id|aloc_active_ind|aloc_loc_record_id|aloc_lat_deg|aloc_lat_mm|aloc_lat_ss|aloc_lat_dir|aloc_long_deg|aloc_long_mm|aloc_long_ss|aloc_long_dir",
		// The main site, an SFN booster, and a reference point with no antenna.
		"lic-wnuv|Y|loc-main|39|20|10.4|N|76|38|57.9|W",
		"lic-wnuv|Y|loc-booster|39|24|10.4|N|76|36|10.8|W",
		"lic-wnuv|Y|loc-ref|39|0|0|N|76|0|0|W",
		"lic-wnuv|N|loc-old|38|0|0|N|75|0|0|W",
		"lic-fm|Y|loc-fm|39|0|0|N|76|0|0|W",
	)
	antenna := table("aant_aloc_loc_record_id|aant_active_ind|aant_antenna_record_id|aant_rc_haat",
		"loc-main|Y|ant-main|372.8",
		"loc-booster|Y|ant-booster|110.0",
		"loc-old|Y|ant-old|50",
	)
	frequency := table("aafq_aant_antenna_record_id|aafq_active_ind|aafq_power_erp_kw",
		"ant-main|Y|750",
		"ant-booster|Y|7.0",
	)

	sites, err := Parse(facility, location, antenna, frequency)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(sites, func(a, b Site) int { return int(*b.ERPkW - *a.ERPkW) })
	if len(sites) != 2 {
		t.Fatalf("got %d sites, want WNUV's main and booster sites: %+v", len(sites), sites)
	}
	main, booster := sites[0], sites[1]
	if main.Callsign != "WNUV" || main.Channel != 25 || !main.ATSC3 || main.TSID == nil || *main.TSID != 1409 {
		t.Errorf("main site facility fields = %+v", main)
	}
	wantLat, wantLon := 39+20.0/60+10.4/3600, -(76 + 38.0/60 + 57.9/3600)
	if math.Abs(main.Point.Lat-wantLat) > 1e-9 || math.Abs(main.Point.Lon-wantLon) > 1e-9 {
		t.Errorf("main site at %+v, want %v, %v", main.Point, wantLat, wantLon)
	}
	if *main.ERPkW != 750 || *main.HAATm != 372.8 || *booster.ERPkW != 7 || *booster.HAATm != 110 {
		t.Errorf("ERP/HAAT: main %v kW %v m, booster %v kW %v m", *main.ERPkW, *main.HAATm, *booster.ERPkW, *booster.HAATm)
	}
}

func TestDistanceAndBearing(t *testing.T) {
	origin := Point{0, 0}
	oneDegreeKm := 2 * math.Pi * earthRadiusKm / 360
	for _, c := range []struct {
		to      Point
		bearing float64
	}{
		{Point{1, 0}, 0},
		{Point{0, 1}, 90},
		{Point{-1, 0}, 180},
		{Point{0, -1}, 270},
	} {
		if km := DistanceKm(origin, c.to); math.Abs(km-oneDegreeKm) > 1e-6 {
			t.Errorf("distance to %+v = %v km, want %v", c.to, km, oneDegreeKm)
		}
		if b := BearingDeg(origin, c.to); math.Abs(b-c.bearing) > 1e-9 {
			t.Errorf("bearing to %+v = %v, want %v", c.to, b, c.bearing)
		}
	}
}

func TestMatch(t *testing.T) {
	tsid := func(v int) *int { return &v }
	receiver := &Point{39.40, -76.60}
	near := Point{39.34, -76.65} // about 8 km away
	far := Point{38.94, -77.08}  // about 65 km away
	sites := []Site{
		{FacilityID: 1, Callsign: "NEAR1", Channel: 27, TSID: tsid(100), Point: near},
		{FacilityID: 2, Callsign: "FAR1", Channel: 27, TSID: tsid(200), Point: far},
		{FacilityID: 3, Callsign: "NEAR3", Channel: 25, Point: near},
		{FacilityID: 4, Callsign: "FAR3", Channel: 25, ATSC3: true, Point: far},
		{FacilityID: 4, Callsign: "FAR3", Channel: 25, ATSC3: true, Point: Point{39.0, -77.0}},
		{FacilityID: 5, Callsign: "DISTANT", Channel: 30, Point: Point{34.05, -118.24}},
	}
	callsigns := func(got []Site) []string {
		var out []string
		for _, s := range got {
			out = append(out, s.Callsign)
		}
		return out
	}
	for _, c := range []struct {
		name     string
		rx       Received
		receiver *Point
		want     []string
	}{
		{"ATSC 1.0 TSID beats distance", Received{RFChannel: 27, TSID: tsid(200)}, receiver, []string{"FAR1"}},
		{"unknown TSID falls back to nearest", Received{RFChannel: 27, TSID: tsid(999)}, receiver, []string{"NEAR1"}},
		{"ATSC 3.0 prefers 3.0 licensees, with every site", Received{RFChannel: 25, ATSC3: true}, receiver, []string{"FAR3", "FAR3"}},
		{"ambiguous without a receiver location", Received{RFChannel: 27}, nil, nil},
		{"unambiguous without a receiver location", Received{RFChannel: 30}, nil, []string{"DISTANT"}},
		{"out of range", Received{RFChannel: 30}, receiver, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := callsigns(Match(sites, c.rx, c.receiver)); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
