package hdhr

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

// Device is an HDHomeRun reachable at a host address.
type Device struct {
	host string
	ctl  *control
	http *http.Client
}

func NewDevice(host string) *Device {
	return &Device{
		host: host,
		ctl:  &control{addr: net.JoinHostPort(host, controlPort)},
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

func (d *Device) Close() { d.ctl.close() }

func (d *Device) Get(item string) (string, error) { return d.ctl.getset(item, nil, 0) }

// Set writes item=value. A non-zero lockkey proves ownership of a locked tuner.
func (d *Device) Set(item, value string, lockkey uint32) (string, error) {
	return d.ctl.getset(item, &value, lockkey)
}

// LocalIP returns this host's IP address as the device sees it, which is how
// the device identifies the owner of a tuner lock.
func (d *Device) LocalIP() (string, error) {
	if _, err := d.Get("/sys/model"); err != nil {
		return "", err
	}
	return d.ctl.localIP(), nil
}

// ForceReleaseLock clears a tuner lock without its lockkey and untunes it.
func (d *Device) ForceReleaseLock(tuner int) error {
	if _, err := d.Set(TunerItem(tuner, "lockkey"), "force", 0); err != nil {
		return err
	}
	return d.Tune(tuner, "none", 0)
}

func TunerItem(tuner int, name string) string { return fmt.Sprintf("/tuner%d/%s", tuner, name) }

func (d *Device) TunerStatus(tuner int) (TunerStatus, error) {
	raw, err := d.Get(TunerItem(tuner, "status"))
	if err != nil {
		return TunerStatus{}, err
	}
	return ParseTunerStatus(raw)
}

func (d *Device) TunerDebug(tuner int) (DebugInfo, error) {
	raw, err := d.Get(TunerItem(tuner, "debug"))
	if err != nil {
		return DebugInfo{}, err
	}
	return ParseDebug(raw)
}

func (d *Device) PLPInfo(tuner int) (PLPInfo, error) {
	raw, err := d.Get(TunerItem(tuner, "plpinfo"))
	if err != nil {
		return PLPInfo{}, err
	}
	return ParsePLPInfo(raw)
}

func (d *Device) StreamInfo(tuner int) (StreamInfo, error) {
	raw, err := d.Get(TunerItem(tuner, "streaminfo"))
	if err != nil {
		return StreamInfo{}, err
	}
	return ParseStreamInfo(raw)
}

// L1Detail returns the raw base64 L1 signaling, or "" when none is available.
func (d *Device) L1Detail(tuner int) (string, error) {
	raw, err := d.Get(TunerItem(tuner, "l1detail"))
	if err != nil || raw == "none" {
		return "", err
	}
	return raw, nil
}

// Tune sets the tuner channel, e.g. "8vsb:551000000" or "atsc3:539000000:0+1".
func (d *Device) Tune(tuner int, channel string, lockkey uint32) error {
	_, err := d.Set(TunerItem(tuner, "channel"), channel, lockkey)
	return err
}

func (d *Device) AcquireLock(tuner int, lockkey uint32) error {
	_, err := d.Set(TunerItem(tuner, "lockkey"), strconv.FormatUint(uint64(lockkey), 10), 0)
	return err
}

// RenewLock re-asserts a lock this client holds. The FLEX 4K drops a lock
// about 30 seconds after the last set made with its lockkey; reads do not
// count.
func (d *Device) RenewLock(tuner int, lockkey uint32) error {
	_, err := d.Set(TunerItem(tuner, "lockkey"), strconv.FormatUint(uint64(lockkey), 10), lockkey)
	return err
}

func (d *Device) ReleaseLock(tuner int, lockkey uint32) error {
	_, err := d.Set(TunerItem(tuner, "lockkey"), "none", lockkey)
	return err
}

// Discover is the device's /discover.json. DeviceAuth is deliberately omitted.
type Discover struct {
	FriendlyName    string `json:"FriendlyName"`
	ModelNumber     string `json:"ModelNumber"`
	FirmwareName    string `json:"FirmwareName"`
	FirmwareVersion string `json:"FirmwareVersion"`
	DeviceID        string `json:"DeviceID"`
	TunerCount      int    `json:"TunerCount"`
}

// LineupEntry is one channel from the device's /lineup.json.
type LineupEntry struct {
	GuideNumber    string `json:"GuideNumber"`
	GuideName      string `json:"GuideName"`
	VideoCodec     string `json:"VideoCodec"`
	AudioCodec     string `json:"AudioCodec"`
	HD             int    `json:"HD"`
	DRM            int    `json:"DRM"`
	SignalStrength int    `json:"SignalStrength"`
	SignalQuality  int    `json:"SignalQuality"`
}

func (d *Device) Discover(ctx context.Context) (Discover, error) {
	var v Discover
	err := d.getJSON(ctx, "/discover.json", &v)
	return v, err
}

func (d *Device) Lineup(ctx context.Context) ([]LineupEntry, error) {
	var v []LineupEntry
	err := d.getJSON(ctx, "/lineup.json", &v)
	return v, err
}

func (d *Device) getJSON(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+d.host+path, nil)
	if err != nil {
		return err
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("hdhr: GET %s: %s", path, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
