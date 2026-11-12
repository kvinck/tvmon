package fcc

import (
	"math"
	"slices"
)

// Point is a WGS84/NAD83 position in decimal degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

const earthRadiusKm = 6371.0088

func radians(deg float64) float64 { return deg * math.Pi / 180 }

// DistanceKm is the great-circle distance between two points.
func DistanceKm(a, b Point) float64 {
	dLat := radians(b.Lat - a.Lat)
	dLon := radians(b.Lon - a.Lon)
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(radians(a.Lat))*math.Cos(radians(b.Lat))*math.Pow(math.Sin(dLon/2), 2)
	return 2 * earthRadiusKm * math.Asin(math.Sqrt(h))
}

// BearingDeg is the initial compass bearing from a to b, 0 to 360 degrees
// clockwise from true north.
func BearingDeg(a, b Point) float64 {
	lat1, lat2 := radians(a.Lat), radians(b.Lat)
	dLon := radians(b.Lon - a.Lon)
	y := math.Sin(dLon) * math.Cos(lat2)
	x := math.Cos(lat1)*math.Sin(lat2) - math.Sin(lat1)*math.Cos(lat2)*math.Cos(dLon)
	return math.Mod(math.Atan2(y, x)*180/math.Pi+360, 360)
}

// maxRangeKm bounds how far away a matched facility may be. Tropospheric
// ducting aside, over-the-air reception stops well short of this.
const maxRangeKm = 300

// Received describes a transmitter as tvmon received it.
type Received struct {
	RFChannel int
	ATSC3     bool
	// TSID is the ATSC 1.0 TSID read from the broadcast, if any. ATSC 3.0
	// BSIDs are not registered with the FCC, so they are not used.
	TSID *int
}

// Match finds the facility that a received transmitter most likely is,
// and returns all of its sites. Sites must be on the transmitter's RF
// channel. An ATSC 1.0 TSID that matches exactly one facility decides;
// otherwise ATSC 3.0 transmitters consider only facilities licensed for
// ATSC 3.0, and the facility with the site nearest the receiver wins. With
// no receiver location, only an unambiguous candidate is returned.
func Match(sites []Site, rx Received, receiver *Point) []Site {
	onChannel := slices.DeleteFunc(slices.Clone(sites), func(s Site) bool { return s.Channel != rx.RFChannel })

	if !rx.ATSC3 && rx.TSID != nil {
		byTSID := slices.DeleteFunc(slices.Clone(onChannel), func(s Site) bool { return s.TSID == nil || *s.TSID != *rx.TSID })
		if facilities(byTSID) == 1 {
			return byTSID
		}
	}
	candidates := onChannel
	if rx.ATSC3 {
		if atsc3 := slices.DeleteFunc(slices.Clone(onChannel), func(s Site) bool { return !s.ATSC3 }); len(atsc3) > 0 {
			candidates = atsc3
		}
	}

	if receiver == nil {
		if facilities(candidates) == 1 {
			return candidates
		}
		return nil
	}
	best, bestKm := -1, math.Inf(1)
	for _, s := range candidates {
		if km := DistanceKm(*receiver, s.Point); km < bestKm {
			best, bestKm = s.FacilityID, km
		}
	}
	if best < 0 || bestKm > maxRangeKm {
		return nil
	}
	return slices.DeleteFunc(candidates, func(s Site) bool { return s.FacilityID != best })
}

func facilities(sites []Site) int {
	ids := map[int]bool{}
	for _, s := range sites {
		ids[s.FacilityID] = true
	}
	return len(ids)
}
