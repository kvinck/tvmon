package atsc3

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"net/netip"
	"slices"
	"time"
)

// GroupCapture is what one capture of a PLP selection contained.
type GroupCapture struct {
	PLPs []int
	// Err is set when the capture could not be made.
	Err error
	// Start and End span the captured packets.
	Start, End time.Time
	// Bytes is the IP traffic seen per destination.
	Bytes map[netip.AddrPort]int64
	// Tables holds the last copy of each LLS table seen.
	Tables map[uint8]LLSTable
	// TableErrors are LLS datagrams that could not be decoded.
	TableErrors []string
}

// ReadCapture tallies an ipv4-pcap capture of the PLP selection plps.
func ReadCapture(r io.Reader, plps []int) GroupCapture {
	g := GroupCapture{PLPs: plps, Bytes: map[netip.AddrPort]int64{}, Tables: map[uint8]LLSTable{}}
	errSeen := map[string]bool{}
	g.Err = ReadUDP(r, func(d Datagram) {
		if g.Start.IsZero() {
			g.Start = d.Time
		}
		g.End = d.Time
		g.Bytes[d.Dst] += int64(d.Size)
		if d.Dst != LLSAddress {
			return
		}
		tables, err := ParseLLS(d.Payload)
		if err != nil {
			if !errSeen[err.Error()] {
				errSeen[err.Error()] = true
				g.TableErrors = append(g.TableErrors, err.Error())
			}
			return
		}
		for _, t := range tables {
			g.Tables[t.ID] = t
		}
	})
	return g
}

// Seconds is the span of captured traffic, used as the bitrate interval.
func (g GroupCapture) Seconds() float64 { return g.End.Sub(g.Start).Seconds() }

// Owner kinds for traffic flows.
const (
	OwnerSignaling = "signaling"
	OwnerService   = "service"
	OwnerDatacast  = "datacast"
	OwnerUnknown   = "unknown"
)

// Flow is the traffic to one destination within one PLP selection.
type Flow struct {
	Address netip.AddrPort `json:"address"`
	// Group indexes Snapshot.Groups.
	Group int     `json:"group"`
	Bps   float64 `json:"bps"`
	Owner string  `json:"owner"`
	// ServiceID is set when Owner is OwnerService.
	ServiceID *int `json:"serviceId"`
	// Name is the owning service or datacast's name, or "" when unknown.
	Name string `json:"name"`
}

// Group summarizes one captured PLP selection.
type Group struct {
	PLPs    []int   `json:"plps"`
	Seconds float64 `json:"seconds"`
	Bps     float64 `json:"bps"`
	// Error is why the capture failed, or "".
	Error string `json:"error"`
}

// Service is an SLT service with the traffic attributed to it.
type Service struct {
	SLTService
	Bps float64 `json:"bps"`
	// Groups indexes the PLP selections its traffic was seen in.
	Groups []int `json:"groups"`
}

// DatacastUsage is a datacast with the traffic attributed to it.
type DatacastUsage struct {
	Datacast
	Bps float64 `json:"bps"`
}

// Table names an LLS table that was received.
type Table struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
	Signed  bool   `json:"signed"`
}

// Snapshot is a station's ATSC 3.0 signaling and traffic, combined from a
// capture of each PLP selection.
type Snapshot struct {
	Captured     time.Time       `json:"captured"`
	Groups       []Group         `json:"groups"`
	BSID         *int            `json:"bsid"`
	Services     []Service       `json:"services"`
	SystemTime   *SystemTime     `json:"systemTime"`
	Certificates []Certificate   `json:"certificates"`
	Datacasts    []DatacastUsage `json:"datacasts"`
	Flows        []Flow          `json:"flows"`
	Tables       []Table         `json:"tables"`
	// Errors are signaling that was received but could not be decoded.
	Errors []string `json:"errors"`
}

// Build combines the captures of a station's PLP selections.
func Build(captured time.Time, captures []GroupCapture) Snapshot {
	s := Snapshot{
		Captured:     captured,
		Groups:       []Group{},
		Services:     []Service{},
		Certificates: []Certificate{},
		Datacasts:    []DatacastUsage{},
		Flows:        []Flow{},
		Tables:       []Table{},
		Errors:       []string{},
	}
	tables := map[uint8]LLSTable{}
	for _, g := range captures {
		maps.Copy(tables, g.Tables)
		s.Errors = append(s.Errors, g.TableErrors...)
	}
	s.decodeTables(tables)

	for i, g := range captures {
		group := Group{PLPs: g.PLPs, Seconds: g.Seconds()}
		if group.PLPs == nil {
			group.PLPs = []int{}
		}
		if g.Err != nil {
			group.Error = g.Err.Error()
		}
		for addr, n := range g.Bytes {
			if group.Seconds <= 0 {
				break
			}
			f := Flow{Address: addr, Group: i, Bps: float64(n) * 8 / group.Seconds}
			s.attribute(&f)
			group.Bps += f.Bps
			s.Flows = append(s.Flows, f)
		}
		s.Groups = append(s.Groups, group)
	}
	slices.SortFunc(s.Flows, func(a, b Flow) int { return cmp.Compare(b.Bps, a.Bps) })
	for i := range s.Services {
		slices.Sort(s.Services[i].Groups)
	}
	return s
}

func (s *Snapshot) decodeTables(tables map[uint8]LLSTable) {
	ids := make([]uint8, 0, len(tables))
	for id := range tables {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		t := tables[id]
		s.Tables = append(s.Tables, Table{Name: TableName(id), Version: int(t.Version), Signed: t.Signed})
		var err error
		switch id {
		case TableSLT:
			var bsid int
			var services []SLTService
			bsid, services, err = ParseSLT(t.XML)
			if err == nil {
				s.BSID = &bsid
				for _, svc := range services {
					s.Services = append(s.Services, Service{SLTService: svc, Groups: []int{}})
				}
			}
		case TableSystemTime:
			var st SystemTime
			st, err = ParseSystemTime(t.XML)
			if err == nil {
				s.SystemTime = &st
			}
		case TableCDT:
			s.Certificates, err = ParseCDT(t.XML)
		case TableUserDefined:
			var ds []Datacast
			ds, err = ParseDatacasts(t.XML)
			for _, d := range ds {
				s.Datacasts = append(s.Datacasts, DatacastUsage{Datacast: d})
			}
		}
		if err != nil {
			s.Errors = append(s.Errors, fmt.Sprintf("%s: %v", TableName(id), err))
		}
	}
}

// attribute assigns a flow to signaling, a service or a datacast, and adds
// its bitrate to that owner.
func (s *Snapshot) attribute(f *Flow) {
	f.Owner = OwnerUnknown
	if f.Address == LLSAddress {
		f.Owner, f.Name = OwnerSignaling, "LLS"
		return
	}
	// A service's media normally shares its signaling's multicast group, on
	// the same port for these broadcasts and sometimes on another one, so
	// an exact match is preferred over a match on the address alone.
	match := -1
	for i, svc := range s.Services {
		if svc.SLS == nil {
			continue
		}
		if *svc.SLS == f.Address {
			match = i
			break
		}
		if match < 0 && svc.SLS.Addr() == f.Address.Addr() {
			match = i
		}
	}
	if match >= 0 {
		svc := &s.Services[match]
		f.Owner, f.ServiceID, f.Name = OwnerService, &svc.ID, svc.ShortName
		svc.Bps += f.Bps
		if !slices.Contains(svc.Groups, f.Group) {
			svc.Groups = append(svc.Groups, f.Group)
		}
		return
	}
	for i := range s.Datacasts {
		if s.Datacasts[i].Address == f.Address {
			f.Owner, f.Name = OwnerDatacast, s.Datacasts[i].Name
			s.Datacasts[i].Bps += f.Bps
			return
		}
	}
}
