package hdhr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const streamPort = "5004"

// ErrTunerBusy means the device refused a stream because the tuner is locked
// or already in use by another client.
var ErrTunerBusy = errors.New("hdhr: tuner busy")

// Stream is an HTTP stream from one tuner: MPEG-TS for a virtual channel,
// or a packet capture on DEV firmware.
type Stream struct {
	Body        io.ReadCloser
	ContentType string
}

// OpenStream starts an HTTP stream from a specific tuner. resource is a
// channel such as "v13.1" or "ch539000000p0p1"; query carries options such
// as format and duration. The stream ends when the device finishes the
// requested duration, the body is closed, or ctx is cancelled.
func (d *Device) OpenStream(ctx context.Context, tuner int, resource string, query url.Values) (*Stream, error) {
	u := url.URL{
		Scheme:   "http",
		Host:     d.host + ":" + streamPort,
		Path:     fmt.Sprintf("/tuner%d/%s", tuner, resource),
		RawQuery: query.Encode(),
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusOK {
		return &Stream{Body: resp.Body, ContentType: resp.Header.Get("Content-Type")}, nil
	}
	defer resp.Body.Close()
	// The device explains refusals in a header, e.g. "804 Tuner In Use" or
	// "807 No Video Data"; only in-use means another tuner may work.
	reason := resp.Header.Get("X-HDHomeRun-Error")
	if strings.HasPrefix(reason, "804 ") {
		return nil, ErrTunerBusy
	}
	if reason == "" {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		reason = resp.Status + " " + strings.TrimSpace(string(msg))
	}
	return nil, fmt.Errorf("hdhr: %s: %s", resource, reason)
}

// streamClient has no overall timeout because streams run for as long as
// they are wanted; their lifetime is bounded by the request context.
var streamClient = &http.Client{}

// CaptureResource addresses an RF frequency such as "ch201000000" for an
// ATSC 1.0 full multiplex. For an ATSC 3.0 capture, plps selects the PLPs
// (e.g. "ch539000000p0p1"); an empty selection uses the device's default.
func CaptureResource(freqHz int64, plps []int) string {
	var b strings.Builder
	b.WriteString("ch")
	b.WriteString(strconv.FormatInt(freqHz, 10))
	for _, id := range plps {
		b.WriteString("p")
		b.WriteString(strconv.Itoa(id))
	}
	return b.String()
}
