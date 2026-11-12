package atsc3

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type sltXML struct {
	BSID     int `xml:"bsid,attr"`
	Services []struct {
		ID                int    `xml:"serviceId,attr"`
		Major             int    `xml:"majorChannelNo,attr"`
		Minor             int    `xml:"minorChannelNo,attr"`
		ShortName         string `xml:"shortServiceName,attr"`
		Category          int    `xml:"serviceCategory,attr"`
		Protected         bool   `xml:"protected,attr"`
		Hidden            bool   `xml:"hidden,attr"`
		BroadbandRequired bool   `xml:"broadbandAccessRequired,attr"`
		GlobalID          string `xml:"globalServiceID,attr"`
		Signaling         *struct {
			Protocol int    `xml:"slsProtocol,attr"`
			DestIP   string `xml:"slsDestinationIpAddress,attr"`
			DestPort uint16 `xml:"slsDestinationUdpPort,attr"`
		} `xml:"BroadcastSvcSignaling"`
	} `xml:"Service"`
}

// SLTService is one service listed in the Service List Table (A/331 6.3).
type SLTService struct {
	ID        int    `json:"id"`
	Major     int    `json:"major"`
	Minor     int    `json:"minor"`
	ShortName string `json:"shortName"`
	Category  string `json:"category"`
	// Protected services have encrypted (DRM) components.
	Protected bool `json:"protected"`
	Hidden    bool `json:"hidden"`
	// BroadbandRequired services need an internet connection to present.
	BroadbandRequired bool   `json:"broadbandRequired"`
	GlobalID          string `json:"globalId"`
	// Protocol is how the service is delivered: "ROUTE", "MMT", or "" when
	// it has no broadcast signaling.
	Protocol string `json:"protocol"`
	// SLS is where the service's signaling is sent, if broadcast.
	SLS *netip.AddrPort `json:"sls"`
}

func serviceCategory(c int) string {
	switch c {
	case 1:
		return "Linear A/V"
	case 2:
		return "Linear audio"
	case 3:
		return "App-based"
	case 4:
		return "ESG"
	case 5:
		return "Emergency alert"
	default:
		return "Category " + strconv.Itoa(c)
	}
}

func slsProtocol(p int) string {
	switch p {
	case 1:
		return "ROUTE"
	case 2:
		return "MMT"
	default:
		return "Protocol " + strconv.Itoa(p)
	}
}

// ParseSLT returns the broadcast stream ID and services of an SLT.
func ParseSLT(doc []byte) (int, []SLTService, error) {
	var slt sltXML
	if err := xml.Unmarshal(doc, &slt); err != nil {
		return 0, nil, err
	}
	services := make([]SLTService, 0, len(slt.Services))
	for _, s := range slt.Services {
		svc := SLTService{
			ID:                s.ID,
			Major:             s.Major,
			Minor:             s.Minor,
			ShortName:         s.ShortName,
			Category:          serviceCategory(s.Category),
			Protected:         s.Protected,
			Hidden:            s.Hidden,
			BroadbandRequired: s.BroadbandRequired,
			GlobalID:          s.GlobalID,
		}
		if s.Signaling != nil {
			svc.Protocol = slsProtocol(s.Signaling.Protocol)
			if ip, err := netip.ParseAddr(s.Signaling.DestIP); err == nil {
				ap := netip.AddrPortFrom(ip, s.Signaling.DestPort)
				svc.SLS = &ap
			}
		}
		services = append(services, svc)
	}
	return slt.BSID, services, nil
}

// SystemTime is the broadcast's time signaling (A/331 6.4).
type SystemTime struct {
	// LeapSeconds is the TAI-UTC offset the broadcast uses.
	LeapSeconds int `json:"leapSeconds"`
	// LocalOffset is the station's UTC offset as an XML duration, e.g. "-PT5H".
	LocalOffset string `json:"localOffset"`
}

func ParseSystemTime(doc []byte) (SystemTime, error) {
	var v struct {
		LeapSeconds int    `xml:"currentUtcOffset,attr"`
		LocalOffset string `xml:"utcLocalOffset,attr"`
	}
	err := xml.Unmarshal(doc, &v)
	return SystemTime(v), err
}

// Certificate is a signing certificate from the Certification Data Table.
type Certificate struct {
	Subject      string    `json:"subject"`
	Organization string    `json:"organization"`
	Issuer       string    `json:"issuer"`
	NotBefore    time.Time `json:"notBefore"`
	NotAfter     time.Time `json:"notAfter"`
}

// ParseCDT returns the certificates broadcasters use to sign signaling.
func ParseCDT(doc []byte) ([]Certificate, error) {
	var v struct {
		Certificates []string `xml:"ToBeSignedData>Certificates"`
	}
	if err := xml.Unmarshal(doc, &v); err != nil {
		return nil, err
	}
	certs := []Certificate{}
	for _, b64 := range v.Certificates {
		der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(b64), ""))
		if err != nil {
			return nil, err
		}
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, err
		}
		cert := Certificate{Subject: c.Subject.CommonName, Issuer: c.Issuer.CommonName, NotBefore: c.NotBefore, NotAfter: c.NotAfter}
		if len(c.Subject.Organization) > 0 {
			cert.Organization = c.Subject.Organization[0]
		}
		certs = append(certs, cert)
	}
	return certs, nil
}

// Datacast is a non-television data service announced in a vendor's user
// defined table, such as file delivery or GNSS corrections.
type Datacast struct {
	Name    string         `json:"name"`
	Address netip.AddrPort `json:"address"`
}

// ParseDatacasts finds every element of a user defined table that declares
// a destination with destIP and destPort attributes. The table's schema is
// vendor specific, so the name comes from the element or its nearest
// ancestor that has a name or type attribute. When several elements name
// the same destination, the first one's name is kept.
func ParseDatacasts(doc []byte) ([]Datacast, error) {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	var names []string
	seen := map[netip.AddrPort]bool{}
	out := []Datacast{}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			attrs := map[string]string{}
			for _, a := range t.Attr {
				attrs[a.Name.Local] = a.Value
			}
			name := attrs["name"]
			if name == "" {
				name = attrs["type"]
			}
			if name == "" && len(names) > 0 {
				name = names[len(names)-1]
			}
			names = append(names, name)
			ip, ipErr := netip.ParseAddr(attrs["destIP"])
			port, portErr := strconv.ParseUint(attrs["destPort"], 10, 16)
			if ipErr != nil || portErr != nil {
				continue
			}
			addr := netip.AddrPortFrom(ip, uint16(port))
			if !seen[addr] {
				seen[addr] = true
				out = append(out, Datacast{Name: name, Address: addr})
			}
		case xml.EndElement:
			names = names[:len(names)-1]
		}
	}
}
