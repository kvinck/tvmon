// Package atsc3 decodes ATSC 3.0 broadcast signaling and traffic from the
// IPv4 packet captures produced by HDHomeRun DEV firmware.
package atsc3

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"time"
)

// Datagram is one UDP packet from a capture.
type Datagram struct {
	Time time.Time
	Dst  netip.AddrPort
	// Size is the IP packet length, used for bitrates.
	Size int
	// Payload is reused for the next datagram; copy it to keep it.
	Payload []byte
}

// pcap link types carrying bare IPv4 packets.
const (
	linkTypeRaw  = 101
	linkTypeIPv4 = 228
)

// maxRecord bounds a single capture record so a corrupt length cannot force
// a huge allocation; IPv4 packets are at most 64 KiB.
const maxRecord = 1 << 17

// ReadUDP calls fn for every unfragmented UDP datagram in a classic pcap
// stream of raw IPv4 packets, as written by the DEV firmware's ipv4-pcap
// format. Other packets are skipped. A capture cut short mid-record (the
// device ends the stream at its duration) is not an error.
func ReadUDP(r io.Reader, fn func(Datagram)) error {
	br := bufio.NewReader(r)
	var hdr [24]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return fmt.Errorf("pcap header: %w", err)
	}
	var order binary.ByteOrder
	var nanos bool
	switch binary.BigEndian.Uint32(hdr[:4]) {
	case 0xa1b2c3d4:
		order = binary.BigEndian
	case 0xd4c3b2a1:
		order = binary.LittleEndian
	case 0xa1b23c4d:
		order, nanos = binary.BigEndian, true
	case 0x4d3cb2a1:
		order, nanos = binary.LittleEndian, true
	default:
		return errors.New("not a pcap capture")
	}
	if lt := order.Uint32(hdr[20:]); lt != linkTypeRaw && lt != linkTypeIPv4 {
		return fmt.Errorf("pcap link type %d is not raw IPv4", lt)
	}

	var rec [16]byte
	buf := make([]byte, maxRecord)
	for {
		if _, err := io.ReadFull(br, rec[:]); err != nil {
			return endOfCapture(err)
		}
		n := order.Uint32(rec[8:])
		if n > maxRecord {
			return fmt.Errorf("pcap record of %d bytes", n)
		}
		pkt := buf[:n]
		if _, err := io.ReadFull(br, pkt); err != nil {
			return endOfCapture(err)
		}
		frac := time.Duration(order.Uint32(rec[4:]))
		if !nanos {
			frac *= time.Microsecond
		}
		ts := time.Unix(int64(order.Uint32(rec[:4])), int64(frac))
		if d, ok := udpDatagram(pkt); ok {
			d.Time = ts
			fn(d)
		}
	}
}

func endOfCapture(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}

func udpDatagram(pkt []byte) (Datagram, bool) {
	if len(pkt) < 20 || pkt[0]>>4 != 4 || pkt[9] != 17 {
		return Datagram{}, false
	}
	ihl := int(pkt[0]&0x0f) * 4
	// Skip fragments: only an unfragmented packet has both ports and the
	// whole payload.
	if fragment := binary.BigEndian.Uint16(pkt[6:]); fragment&0x3fff != 0 {
		return Datagram{}, false
	}
	if ihl < 20 || len(pkt) < ihl+8 {
		return Datagram{}, false
	}
	dst, _ := netip.AddrFromSlice(pkt[16:20])
	port := binary.BigEndian.Uint16(pkt[ihl+2:])
	return Datagram{
		Dst:     netip.AddrPortFrom(dst, port),
		Size:    int(binary.BigEndian.Uint16(pkt[2:])),
		Payload: pkt[ihl+8:],
	}, true
}
