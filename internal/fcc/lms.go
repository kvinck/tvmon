// Package fcc reads TV transmitter sites from the FCC's Licensing and
// Management System (LMS) public database and matches them to received
// transmitters.
package fcc

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	lmsPage = "https://enterpriseefiling.fcc.gov/dataentry/public/tv/lmsDatabase.html"
	lmsBase = "https://enterpriseefiling.fcc.gov/dataentry/api/download/dbfile/"
)

// tvServices are the LMS service codes of TV stations a receiver can pick
// up: full power, Class A, low power and translators.
var tvServices = map[string]bool{"DTV": true, "DCA": true, "LPD": true, "LPT": true}

// Site is one licensed transmitting antenna of a TV facility. A facility
// using a single frequency network has several.
type Site struct {
	FacilityID int    `json:"facilityId"`
	Callsign   string `json:"callsign"`
	// Service is the LMS service code: DTV (full power), DCA (Class A),
	// LPD (low power) or LPT (translator).
	Service string `json:"service"`
	Channel int    `json:"rfChannel"`
	City    string `json:"city"`
	State   string `json:"state"`
	// TSID is the ATSC 1.0 transport stream ID assigned to the facility.
	TSID *int `json:"tsid"`
	// ATSC3 means the facility is licensed to broadcast ATSC 3.0.
	ATSC3 bool  `json:"atsc3"`
	Point Point `json:"point"`
	// ERPkW is the effective radiated power, if listed.
	ERPkW *float64 `json:"erpKw"`
	// HAATm is the antenna's height above average terrain, if listed.
	HAATm *float64 `json:"haatM"`
}

// Dump is the TV sites from one daily LMS export.
type Dump struct {
	// Date is the export's date as published by the FCC.
	Date  time.Time
	Sites []Site
}

var dumpLink = regexp.MustCompile(`dbfile/(\d{2}-\d{2}-\d{4})/facility\.zip`)

// Download fetches the latest LMS export's facility, location, antenna and
// frequency tables (about 70 MB compressed) and returns its TV sites. The
// zip files are buffered in temporary files because zip needs random access.
func Download(ctx context.Context, client *http.Client) (Dump, error) {
	page, err := fetch(ctx, client, lmsPage)
	if err != nil {
		return Dump{}, err
	}
	m := dumpLink.FindSubmatch(page)
	if m == nil {
		return Dump{}, errors.New("fcc: no table downloads found on the LMS database page")
	}
	date, err := time.Parse("01-02-2006", string(m[1]))
	if err != nil {
		return Dump{}, fmt.Errorf("fcc: export date: %w", err)
	}

	names := []string{"facility", "app_location", "app_antenna", "app_antenna_frequency"}
	readers := make([]io.Reader, len(names))
	for i, name := range names {
		r, closeTable, err := downloadTable(ctx, client, lmsBase+string(m[1])+"/"+name+".zip")
		if err != nil {
			return Dump{}, fmt.Errorf("fcc: %s: %w", name, err)
		}
		defer closeTable()
		readers[i] = r
	}
	sites, err := Parse(readers[0], readers[1], readers[2], readers[3])
	return Dump{Date: date, Sites: sites}, err
}

func fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	resp, err := get(ctx, client, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// get requests url with Go's default user agent, which the FCC's CDN
// accepts; it refuses some custom ones.
func get(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("fcc: %s: %s", url, resp.Status)
	}
	return resp, nil
}

// downloadTable saves a zipped table to a temporary file and returns a
// reader for the .dat file inside it.
func downloadTable(ctx context.Context, client *http.Client, url string) (io.Reader, func(), error) {
	resp, err := get(ctx, client, url)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	f, err := os.CreateTemp("", "tvmon-lms-*.zip")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		f.Close()
		os.Remove(f.Name())
	}
	size, err := io.Copy(f, resp.Body)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	zr, err := zip.NewReader(f, size)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	for _, entry := range zr.File {
		if strings.HasSuffix(entry.Name, ".dat") {
			rc, err := entry.Open()
			if err != nil {
				cleanup()
				return nil, nil, err
			}
			return rc, func() { rc.Close(); cleanup() }, nil
		}
	}
	cleanup()
	return nil, nil, errors.New("no .dat file in archive")
}

// Parse joins the LMS facility, app_location, app_antenna and
// app_antenna_frequency tables into the sites of licensed TV facilities.
// A facility's current license is its latest filing version; each of that
// filing's active locations with an active antenna is a site.
func Parse(facility, location, antenna, frequency io.Reader) ([]Site, error) {
	byFiling := map[string]Site{}
	err := readTable(facility, func(r row) {
		if r["facility_status"] != "LICEN" || !tvServices[r["service_code"]] || r["active_ind"] != "Y" {
			return
		}
		id, err1 := strconv.Atoi(r["facility_id"])
		ch, err2 := strconv.Atoi(r["channel"])
		if err1 != nil || err2 != nil || r["latest_filing_version_id"] == "" {
			return
		}
		s := Site{
			FacilityID: id,
			Callsign:   r["callsign"],
			Service:    r["service_code"],
			Channel:    ch,
			City:       r["community_served_city"],
			State:      r["community_served_state"],
			ATSC3:      r["atsc3_ind"] == "Y",
		}
		if tsid, err := strconv.Atoi(r["tsid_dtv"]); err == nil {
			s.TSID = &tsid
		}
		byFiling[r["latest_filing_version_id"]] = s
	})
	if err != nil {
		return nil, fmt.Errorf("facility: %w", err)
	}

	type place struct {
		filing string
		point  Point
	}
	places := map[string]place{} // by location record ID
	err = readTable(location, func(r row) {
		if _, ok := byFiling[r["aloc_aapp_application_id"]]; !ok || r["aloc_active_ind"] != "Y" {
			return
		}
		lat, err1 := dms(r["aloc_lat_deg"], r["aloc_lat_mm"], r["aloc_lat_ss"], r["aloc_lat_dir"])
		lon, err2 := dms(r["aloc_long_deg"], r["aloc_long_mm"], r["aloc_long_ss"], r["aloc_long_dir"])
		if err1 != nil || err2 != nil {
			return
		}
		places[r["aloc_loc_record_id"]] = place{filing: r["aloc_aapp_application_id"], point: Point{Lat: lat, Lon: lon}}
	})
	if err != nil {
		return nil, fmt.Errorf("app_location: %w", err)
	}

	type mast struct {
		location string
		haat     *float64
	}
	masts := map[string]mast{} // by antenna record ID
	err = readTable(antenna, func(r row) {
		if _, ok := places[r["aant_aloc_loc_record_id"]]; !ok || r["aant_active_ind"] != "Y" {
			return
		}
		masts[r["aant_antenna_record_id"]] = mast{location: r["aant_aloc_loc_record_id"], haat: number(r["aant_rc_haat"])}
	})
	if err != nil {
		return nil, fmt.Errorf("app_antenna: %w", err)
	}

	erp := map[string]float64{} // by antenna record ID, the highest listed
	err = readTable(frequency, func(r row) {
		id := r["aafq_aant_antenna_record_id"]
		if _, ok := masts[id]; !ok || r["aafq_active_ind"] != "Y" {
			return
		}
		if kw := number(r["aafq_power_erp_kw"]); kw != nil && *kw > erp[id] {
			erp[id] = *kw
		}
	})
	if err != nil {
		return nil, fmt.Errorf("app_antenna_frequency: %w", err)
	}

	sites := make([]Site, 0, len(masts))
	for id, a := range masts {
		p := places[a.location]
		s := byFiling[p.filing]
		s.Point = p.point
		s.HAATm = a.haat
		if kw, ok := erp[id]; ok {
			s.ERPkW = &kw
		}
		sites = append(sites, s)
	}
	return sites, nil
}

// row is one record of an LMS table, keyed by column name.
type row map[string]string

// readTable calls fn for each record of an LMS .dat file: a header line of
// column names, then records whose fields are separated by "|" and which
// end with "|^|". Fields may contain line breaks.
func readTable(r io.Reader, fn func(row)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	sc.Split(splitRecords)
	var header []string
	for sc.Scan() {
		text := strings.TrimLeft(sc.Text(), "\r\n")
		if text == "" {
			continue
		}
		fields := strings.Split(text, "|")
		if header == nil {
			header = fields
			continue
		}
		rec := make(row, len(header))
		for i, name := range header {
			if i < len(fields) {
				rec[name] = fields[i]
			}
		}
		fn(rec)
	}
	return sc.Err()
}

var recordEnd = []byte("|^|")

func splitRecords(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.Index(data, recordEnd); i >= 0 {
		return i + len(recordEnd), data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

// dms converts degrees, minutes, seconds and a hemisphere letter to signed
// decimal degrees.
func dms(deg, min, sec, dir string) (float64, error) {
	d, err := strconv.ParseFloat(deg, 64)
	if err != nil {
		return 0, err
	}
	var m, s float64
	if min != "" {
		if m, err = strconv.ParseFloat(min, 64); err != nil {
			return 0, err
		}
	}
	if sec != "" {
		if s, err = strconv.ParseFloat(sec, 64); err != nil {
			return 0, err
		}
	}
	v := d + m/60 + s/3600
	if dir == "S" || dir == "W" {
		v = -v
	}
	return v, nil
}

func number(s string) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return nil
	}
	return &v
}
