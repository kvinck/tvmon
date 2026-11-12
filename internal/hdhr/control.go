// Package hdhr talks to an HDHomeRun tuner over its TCP control protocol
// (the protocol hdhomerun_config uses) and its HTTP JSON endpoints.
package hdhr

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	controlPort = "65001"

	typeGetSetReq = 0x0004
	typeGetSetRpy = 0x0005

	tagGetSetName    = 0x03
	tagGetSetValue   = 0x04
	tagErrorMessage  = 0x05
	tagGetSetLockkey = 0x15

	ioTimeout = 5 * time.Second
)

// DeviceError is an error message returned by the device for a get or set,
// such as "invalid channel" or "resource locked".
type DeviceError struct {
	Item    string
	Message string
}

func (e *DeviceError) Error() string { return fmt.Sprintf("%s: %s", e.Item, e.Message) }

// control is a single persistent control connection. The device processes
// one request at a time per connection, so requests are serialized.
type control struct {
	addr string
	mu   sync.Mutex
	conn net.Conn
}

func (c *control) getset(item string, value *string, lockkey uint32) (string, error) {
	req := encodeGetSet(item, value, lockkey)

	c.mu.Lock()
	defer c.mu.Unlock()

	// A persistent connection can be closed by the device while idle, so a
	// failed exchange is retried once on a fresh connection. Every set this
	// application issues is idempotent, which makes the retry safe.
	var lastErr error
	for range 2 {
		if c.conn == nil {
			conn, err := net.DialTimeout("tcp", c.addr, ioTimeout)
			if err != nil {
				return "", err
			}
			c.conn = conn
		}
		rpy, err := c.exchange(req)
		if err != nil {
			c.conn.Close()
			c.conn = nil
			lastErr = err
			continue
		}
		return decodeGetSetReply(item, rpy)
	}
	return "", lastErr
}

func (c *control) exchange(req []byte) ([]byte, error) {
	if err := c.conn.SetDeadline(time.Now().Add(ioTimeout)); err != nil {
		return nil, err
	}
	if _, err := c.conn.Write(req); err != nil {
		return nil, err
	}
	return readPacket(c.conn, typeGetSetRpy)
}

// localIP returns this host's address on the open connection, or "".
func (c *control) localIP() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(c.conn.LocalAddr().String())
	if err != nil {
		return ""
	}
	return host
}

func (c *control) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}

func encodeGetSet(item string, value *string, lockkey uint32) []byte {
	var payload []byte
	payload = appendTag(payload, tagGetSetName, cString(item))
	if value != nil {
		payload = appendTag(payload, tagGetSetValue, cString(*value))
	}
	if lockkey != 0 {
		payload = appendTag(payload, tagGetSetLockkey, binary.BigEndian.AppendUint32(nil, lockkey))
	}

	pkt := binary.BigEndian.AppendUint16(nil, typeGetSetReq)
	pkt = binary.BigEndian.AppendUint16(pkt, uint16(len(payload)))
	pkt = append(pkt, payload...)
	return binary.LittleEndian.AppendUint32(pkt, crc32.ChecksumIEEE(pkt))
}

func cString(s string) []byte { return append([]byte(s), 0) }

// appendTag writes a TLV with the protocol's 1- or 2-byte variable length.
func appendTag(b []byte, tag byte, v []byte) []byte {
	b = append(b, tag)
	if len(v) <= 0x7f {
		b = append(b, byte(len(v)))
	} else {
		b = append(b, byte(len(v)&0x7f)|0x80, byte(len(v)>>7))
	}
	return append(b, v...)
}

func readPacket(r io.Reader, wantType uint16) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	typ := binary.BigEndian.Uint16(hdr[0:])
	n := int(binary.BigEndian.Uint16(hdr[2:]))
	rest := make([]byte, n+4)
	if _, err := io.ReadFull(r, rest); err != nil {
		return nil, err
	}
	payload, crc := rest[:n], binary.LittleEndian.Uint32(rest[n:])
	h := crc32.NewIEEE()
	h.Write(hdr[:])
	h.Write(payload)
	if h.Sum32() != crc {
		return nil, errors.New("hdhr: reply CRC mismatch")
	}
	if typ != wantType {
		return nil, fmt.Errorf("hdhr: unexpected packet type 0x%04x", typ)
	}
	return payload, nil
}

func decodeGetSetReply(item string, payload []byte) (string, error) {
	var value string
	for len(payload) > 0 {
		if len(payload) < 2 {
			return "", errors.New("hdhr: truncated tag")
		}
		tag := payload[0]
		n := int(payload[1])
		payload = payload[2:]
		if n&0x80 != 0 {
			if len(payload) < 1 {
				return "", errors.New("hdhr: truncated tag length")
			}
			n = n&0x7f | int(payload[0])<<7
			payload = payload[1:]
		}
		if len(payload) < n {
			return "", errors.New("hdhr: truncated tag value")
		}
		v := trimNul(payload[:n])
		payload = payload[n:]
		switch tag {
		case tagGetSetValue:
			value = v
		case tagErrorMessage:
			return "", &DeviceError{Item: item, Message: strings.TrimPrefix(v, "ERROR: ")}
		}
	}
	return value, nil
}

func trimNul(b []byte) string {
	for len(b) > 0 && b[len(b)-1] == 0 {
		b = b[:len(b)-1]
	}
	return string(b)
}
