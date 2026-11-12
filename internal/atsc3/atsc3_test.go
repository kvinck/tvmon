package atsc3

import (
	"bytes"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math/big"
	"net/netip"
	"testing"
	"time"
)

type packet struct {
	at      time.Time
	dst     netip.AddrPort
	proto   byte
	frag    uint16
	payload []byte
}

func ipv4(p packet) []byte {
	proto := p.proto
	if proto == 0 {
		proto = 17
	}
	udp := make([]byte, 8+len(p.payload))
	binary.BigEndian.PutUint16(udp[2:], p.dst.Port())
	copy(udp[8:], p.payload)
	ip := make([]byte, 20, 20+len(udp))
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:], uint16(20+len(udp)))
	binary.BigEndian.PutUint16(ip[6:], p.frag)
	ip[9] = proto
	dst := p.dst.Addr().As4()
	copy(ip[16:], dst[:])
	return append(ip, udp...)
}

// pcapFile writes packets as a classic pcap of raw IPv4, in the given byte
// order and timestamp resolution.
func pcapFile(order binary.ByteOrder, nanos bool, packets ...packet) []byte {
	var b bytes.Buffer
	magic := uint32(0xa1b2c3d4)
	if nanos {
		magic = 0xa1b23c4d
	}
	hdr := make([]byte, 24)
	order.PutUint32(hdr, magic)
	order.PutUint16(hdr[4:], 2)
	order.PutUint16(hdr[6:], 4)
	order.PutUint32(hdr[16:], 65535)
	order.PutUint32(hdr[20:], linkTypeRaw)
	b.Write(hdr)
	for _, p := range packets {
		pkt := ipv4(p)
		rec := make([]byte, 16)
		order.PutUint32(rec, uint32(p.at.Unix()))
		frac := uint32(p.at.Nanosecond())
		if !nanos {
			frac /= 1000
		}
		order.PutUint32(rec[4:], frac)
		order.PutUint32(rec[8:], uint32(len(pkt)))
		order.PutUint32(rec[12:], uint32(len(pkt)))
		b.Write(rec)
		b.Write(pkt)
	}
	return b.Bytes()
}

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(s)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// llsTable is an LLS datagram carrying one gzip-compressed table.
func llsTable(t *testing.T, id, version byte, xml string) []byte {
	return append([]byte{id, 0, 0, version}, gz(t, xml)...)
}

// signedLLS wraps tables in a signed multi-table with a dummy signature.
func signedLLS(t *testing.T, tables map[byte]string) []byte {
	b := []byte{TableSignedMultiTable, 0, 0, 1, byte(len(tables))}
	for _, id := range []byte{TableSLT, TableSystemTime} {
		xml, ok := tables[id]
		if !ok {
			continue
		}
		body := gz(t, xml)
		b = append(b, id, 3)
		b = binary.BigEndian.AppendUint16(b, uint16(len(body)))
		b = append(b, body...)
	}
	return append(b, 0, 2, 0xde, 0xad)
}

var errNoData = errors.New("807 No Video Data")

func addr(s string) netip.AddrPort { return netip.MustParseAddrPort(s) }

func TestReadUDP(t *testing.T) {
	at := time.Date(2026, 11, 11, 21, 0, 0, 123456000, time.UTC)
	packets := []packet{
		{at: at, dst: addr("239.255.45.1:8000"), payload: []byte("media")},
		{at: at, dst: addr("239.255.45.1:8000"), proto: 6, payload: []byte("tcp")},
		{at: at, dst: addr("239.255.45.1:8000"), frag: 0x2000, payload: []byte("first fragment")},
		{at: at, dst: addr("239.255.45.1:8000"), frag: 0x0010, payload: []byte("later fragment")},
	}
	for _, tc := range []struct {
		name  string
		order binary.ByteOrder
		nanos bool
	}{
		// The DEV firmware writes big-endian nanosecond captures.
		{"big-endian nanoseconds", binary.BigEndian, true},
		{"little-endian microseconds", binary.LittleEndian, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := pcapFile(tc.order, tc.nanos, packets...)
			// The device ends a capture at its duration, possibly mid-record.
			file = append(file, 0, 0, 0)
			var got []Datagram
			err := ReadUDP(bytes.NewReader(file), func(d Datagram) {
				d.Payload = bytes.Clone(d.Payload)
				got = append(got, d)
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 {
				t.Fatalf("got %d datagrams, want only the unfragmented UDP one", len(got))
			}
			d := got[0]
			if d.Dst != addr("239.255.45.1:8000") || string(d.Payload) != "media" || d.Size != 20+8+5 {
				t.Errorf("datagram = %v %q size %d", d.Dst, d.Payload, d.Size)
			}
			if !d.Time.Equal(at) {
				t.Errorf("time = %v, want %v", d.Time, at)
			}
		})
	}
}

func TestParseLLSUnwrapsSignedMultiTable(t *testing.T) {
	payload := signedLLS(t, map[byte]string{
		TableSLT:        `<SLT bsid="1408"/>`,
		TableSystemTime: `<SystemTime currentUtcOffset="37"/>`,
	})
	tables, err := ParseLLS(payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 {
		t.Fatalf("got %d tables, want 2", len(tables))
	}
	if tables[0].ID != TableSLT || !tables[0].Signed || string(tables[0].XML) != `<SLT bsid="1408"/>` {
		t.Errorf("first table = %+v", tables[0])
	}
	if tables[1].ID != TableSystemTime || string(tables[1].XML) != `<SystemTime currentUtcOffset="37"/>` {
		t.Errorf("second table = %+v", tables[1])
	}
}

func certificateDER(t *testing.T, notAfter time.Time) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "WXYZ Signalling Signing", Organization: []string{"Example Broadcasting"}},
		NotBefore:    notAfter.AddDate(-1, 0, 0),
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

const sltXMLDoc = `<?xml version="1.0" encoding="UTF-8"?>
<SLT xmlns="tag:atsc.org,2016:XMLSchemas/ATSC3/Delivery/SLT/1.0/" bsid="1408">
  <Service serviceId="5002" majorChannelNo="45" minorChannelNo="1" shortServiceName="ROUTE" serviceCategory="1">
    <BroadcastSvcSignaling slsProtocol="1" slsDestinationIpAddress="239.255.45.1" slsDestinationUdpPort="8000"/>
  </Service>
  <Service serviceId="5007" majorChannelNo="54" minorChannelNo="1" shortServiceName="MMT" serviceCategory="1" protected="true">
    <BroadcastSvcSignaling slsProtocol="2" slsDestinationIpAddress="239.255.54.1" slsDestinationUdpPort="8000"/>
  </Service>
  <Service serviceId="5008" majorChannelNo="45" minorChannelNo="10" shortServiceName="WEB" serviceCategory="1" broadbandAccessRequired="true" hidden="true"/>
</SLT>`

func TestBuild(t *testing.T) {
	start := time.Date(2026, 11, 11, 21, 0, 0, 0, time.UTC)
	notAfter := time.Date(2027, 8, 12, 14, 40, 17, 0, time.UTC)
	cdt := `<CertificationData><ToBeSignedData><Certificates>` + certificateDER(t, notAfter) +
		`</Certificates></ToBeSignedData></CertificationData>`
	udst := `<UDST><Services><Service name="RTK"><rsrv destIP="239.255.54.103" destPort="6123"/></Service></Services></UDST>`

	// Over two seconds: 1000 bytes to the ROUTE service's signaling address,
	// 500 to another port of the MMT service's multicast group, 250 to a
	// datacast, and 100 to a destination nothing announces.
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	sized := func(n int) []byte { return make([]byte, n-28) }
	file := pcapFile(binary.BigEndian, true,
		packet{at: at(0), dst: LLSAddress, payload: signedLLS(t, map[byte]string{TableSLT: sltXMLDoc})},
		packet{at: at(100), dst: LLSAddress, payload: llsTable(t, TableCDT, 2, cdt)},
		packet{at: at(200), dst: LLSAddress, payload: llsTable(t, TableUserDefined, 6, udst)},
		packet{at: at(500), dst: addr("239.255.45.1:8000"), payload: sized(1000)},
		packet{at: at(900), dst: addr("239.255.54.1:5100"), payload: sized(500)},
		packet{at: at(1200), dst: addr("239.255.54.103:6123"), payload: sized(250)},
		packet{at: at(2000), dst: addr("239.255.99.9:5000"), payload: sized(100)},
	)
	captures := []GroupCapture{
		ReadCapture(bytes.NewReader(file), []int{0, 1}),
		{PLPs: []int{16}, Err: errNoData},
	}
	s := Build(start, captures)

	if s.BSID == nil || *s.BSID != 1408 {
		t.Errorf("BSID = %v, want 1408", s.BSID)
	}
	if len(s.Services) != 3 {
		t.Fatalf("got %d services, want 3", len(s.Services))
	}
	route, mmt, web := s.Services[0], s.Services[1], s.Services[2]
	if route.Protocol != "ROUTE" || mmt.Protocol != "MMT" || web.Protocol != "" {
		t.Errorf("protocols = %q %q %q", route.Protocol, mmt.Protocol, web.Protocol)
	}
	if route.Protected || !mmt.Protected || !web.BroadbandRequired || !web.Hidden {
		t.Errorf("flags: route %+v mmt %+v web %+v", route.SLTService, mmt.SLTService, web.SLTService)
	}

	const seconds = 2.0
	if want := 1000 * 8 / seconds; route.Bps != want {
		t.Errorf("ROUTE service bitrate = %v, want %v from its signaling address", route.Bps, want)
	}
	if want := 500 * 8 / seconds; mmt.Bps != want {
		t.Errorf("MMT service bitrate = %v, want %v from another port of its multicast group", mmt.Bps, want)
	}
	if len(route.Groups) != 1 || route.Groups[0] != 0 || len(web.Groups) != 0 {
		t.Errorf("service groups: route %v web %v", route.Groups, web.Groups)
	}
	if len(s.Datacasts) != 1 || s.Datacasts[0].Name != "RTK" || s.Datacasts[0].Bps != 250*8/seconds {
		t.Errorf("datacasts = %+v", s.Datacasts)
	}
	owners := map[netip.AddrPort]string{}
	for _, f := range s.Flows {
		owners[f.Address] = f.Owner
	}
	if owners[addr("239.255.99.9:5000")] != OwnerUnknown || owners[LLSAddress] != OwnerSignaling {
		t.Errorf("flow owners = %v", owners)
	}

	if len(s.Certificates) != 1 || s.Certificates[0].Organization != "Example Broadcasting" ||
		!s.Certificates[0].NotAfter.Equal(notAfter) {
		t.Errorf("certificates = %+v", s.Certificates)
	}
	if len(s.Groups) != 2 || s.Groups[0].Seconds != seconds || s.Groups[1].Error == "" {
		t.Errorf("groups = %+v", s.Groups)
	}
	if len(s.Errors) != 0 {
		t.Errorf("errors = %v", s.Errors)
	}
}
