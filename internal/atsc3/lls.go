package atsc3

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
)

// LLSAddress is where every ATSC 3.0 broadcast carries its low level
// signaling (A/331 section 6.1).
var LLSAddress = netip.MustParseAddrPort("224.0.23.60:4937")

// LLS table IDs (A/331 table 6.1). Signed multi-table wraps other tables
// with the broadcaster's signature; user defined is vendor specific.
const (
	TableSLT              = 0x01
	TableRRT              = 0x02
	TableSystemTime       = 0x03
	TableAEAT             = 0x04
	TableOnscreenMessage  = 0x05
	TableCDT              = 0x06
	TableSignedMultiTable = 0xfe
	TableUserDefined      = 0xff
)

// TableName names an LLS table ID for display.
func TableName(id uint8) string {
	switch id {
	case TableSLT:
		return "SLT"
	case TableRRT:
		return "RRT"
	case TableSystemTime:
		return "SystemTime"
	case TableAEAT:
		return "AEAT"
	case TableOnscreenMessage:
		return "OnscreenMessageNotification"
	case TableCDT:
		return "CDT"
	case TableUserDefined:
		return "UserDefined"
	default:
		return fmt.Sprintf("0x%02x", id)
	}
}

// LLSTable is one decompressed LLS table.
type LLSTable struct {
	ID      uint8
	Version uint8
	// Signed is set when the table arrived inside a signed multi-table.
	Signed bool
	XML    []byte
}

// maxTableXML bounds decompression of a single table.
const maxTableXML = 1 << 20

// ParseLLS decodes one LLS datagram into its tables, unwrapping a signed
// multi-table into the tables it carries.
func ParseLLS(payload []byte) ([]LLSTable, error) {
	if len(payload) < 4 {
		return nil, errors.New("lls: short header")
	}
	id, version, body := payload[0], payload[3], payload[4:]
	if id != TableSignedMultiTable {
		xml, err := gunzip(body)
		if err != nil {
			return nil, fmt.Errorf("lls table %s: %w", TableName(id), err)
		}
		return []LLSTable{{ID: id, Version: version, XML: xml}}, nil
	}

	if len(body) < 1 {
		return nil, errors.New("lls: short signed multi-table")
	}
	count, rest := int(body[0]), body[1:]
	tables := make([]LLSTable, 0, count)
	for range count {
		if len(rest) < 4 {
			return nil, errors.New("lls: truncated signed multi-table")
		}
		tid, tver, n := rest[0], rest[1], int(binary.BigEndian.Uint16(rest[2:]))
		if len(rest) < 4+n {
			return nil, errors.New("lls: truncated signed multi-table entry")
		}
		xml, err := gunzip(rest[4 : 4+n])
		if err != nil {
			return nil, fmt.Errorf("lls signed table %s: %w", TableName(tid), err)
		}
		tables = append(tables, LLSTable{ID: tid, Version: tver, Signed: true, XML: xml})
		rest = rest[4+n:]
	}
	return tables, nil
}

func gunzip(b []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out, err := io.ReadAll(io.LimitReader(zr, maxTableXML+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxTableXML {
		return nil, errors.New("table exceeds size limit")
	}
	return out, nil
}
