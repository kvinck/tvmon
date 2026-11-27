package atsc1

import (
	"bytes"

	"github.com/k-danil/go-astits/v3/psi"
)

type Video struct {
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	FrameRate   float64 `json:"frameRate,omitempty"`
	AspectRatio string  `json:"aspectRatio,omitempty"`
	Chroma      string  `json:"chroma,omitempty"`
	Progressive *bool   `json:"progressive,omitempty"`
	HeaderBPS   int64   `json:"headerBps,omitempty"`
}

type Audio struct {
	SampleRate    int    `json:"sampleRate"`
	ChannelLayout string `json:"channelLayout"`
	HeaderBPS     int    `json:"headerBps"`
}

// mediaProbe inspects the first usable MPEG-2 sequence header or AC-3 sync
// frame. It only retains enough bytes to recognize a header split across TS
// packets, rather than buffering the media or decoding frames.
type mediaProbe struct {
	streamType psi.StreamType
	video      *Video
	audio      *Audio
	inPES      bool
	pesHeader  [9]byte
	pesRead    int
	pesSkip    int
	tail       [10]byte
	tailLength int
}

func (p *mediaProbe) reset() {
	p.inPES, p.pesRead, p.pesSkip, p.tailLength = false, 0, 0, 0
	if p.video != nil && p.video.Progressive == nil {
		p.video = nil
	}
}

func (p *mediaProbe) feed(start bool, payload []byte) {
	if p.audio != nil || p.video != nil && p.video.Progressive != nil {
		return
	}
	if start {
		p.inPES, p.pesRead, p.pesSkip = true, 0, 0
	}
	if !p.inPES {
		return
	}
	if p.pesRead < len(p.pesHeader) {
		n := copy(p.pesHeader[p.pesRead:], payload)
		p.pesRead += n
		payload = payload[n:]
		if p.pesRead < len(p.pesHeader) {
			return
		}
		// Together the start code, stream ID, length and flags tell us
		// where the optional PES header ends and the media bytes start.
		if !bytes.HasPrefix(p.pesHeader[:], []byte{0, 0, 1}) || p.pesHeader[6]&0xc0 != 0x80 {
			p.reset()
			return
		}
		p.pesSkip = int(p.pesHeader[8])
	}
	skip := min(p.pesSkip, len(payload))
	p.pesSkip -= skip
	payload = payload[skip:]
	var buf [10 + 184]byte
	copy(buf[:], p.tail[:p.tailLength])
	data := buf[:p.tailLength+copy(buf[p.tailLength:], payload)]
	switch p.streamType {
	case psi.StreamTypeMPEG2Video:
		p.readMPEG2(data)
	case psi.StreamTypeAC3Audio:
		p.audio = readAC3(data)
	}
	p.tailLength = copy(p.tail[:], data[max(0, len(data)-len(p.tail)):])
}

func (p *mediaProbe) readMPEG2(data []byte) {
	for len(data) >= 10 {
		i := bytes.Index(data, []byte{0, 0, 1})
		if i < 0 || len(data)-i < 10 {
			return
		}
		header := data[i+4:]
		switch data[i+3] {
		case 0xb3: // sequence_header()
			if len(header) < 7 {
				return
			}
			p.video = parseSequenceHeader(header)
		case 0xb5: // extension_start_code
			if p.video != nil && header[0]>>4 == 1 {
				p.video.applySequenceExtension(header)
				return
			}
		}
		data = header
	}
}

var mpegFrameRates = [...]float64{0, 24_000.0 / 1001, 24, 25, 30_000.0 / 1001, 30, 50, 60_000.0 / 1001, 60}
var mpegAspectRatios = [...]string{"", "1:1", "4:3", "16:9", "2.21:1"}

func parseSequenceHeader(header []byte) *Video {
	width := int(header[0])<<4 | int(header[1]>>4)
	height := int(header[1]&0xf)<<8 | int(header[2])
	if width == 0 || height == 0 || header[6]&0x20 == 0 {
		return nil
	}
	v := &Video{Width: width, Height: height}
	if code := header[3] >> 4; int(code) < len(mpegAspectRatios) {
		v.AspectRatio = mpegAspectRatios[code]
	}
	if code := header[3] & 0xf; int(code) < len(mpegFrameRates) {
		v.FrameRate = mpegFrameRates[code]
	}
	rateValue := int64(header[4])<<10 | int64(header[5])<<2 | int64(header[6]>>6)
	v.HeaderBPS = rateValue * 400
	return v
}

func (v *Video) applySequenceExtension(header []byte) {
	progressive := header[1]&0x08 != 0
	v.Progressive = &progressive
	v.Chroma = [...]string{"", "4:2:0", "4:2:2", "4:4:4"}[header[1]>>1&3]
	v.Width |= (int(header[1]) & 1) << 13
	v.Width |= int(header[2]>>7) << 12
	v.Height |= int(header[2]>>5&3) << 12
	rateExtension := int64(header[2]&31)<<7 | int64(header[3]>>1)
	rateValue := rateExtension<<18 | v.HeaderBPS/400
	if rateValue == 0x3fffffff {
		v.HeaderBPS = 0
	} else {
		v.HeaderBPS = rateValue * 400
	}
	v.FrameRate *= float64((header[5]>>5&3)+1) / float64((header[5]&31)+1)
}

var ac3Rates = [...]int{32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 448, 512, 576, 640}
var ac3SampleRates = [...]int{48000, 44100, 32000}
var ac3Layouts = [...]string{"Dual mono", "Mono", "Stereo", "3.0", "3.0 (surround)", "4.0", "Quad", "5.0"}
var ac3LFELayouts = [...]string{"Dual mono + LFE", "1.1", "2.1", "3.1", "3.1 (surround)", "4.1", "4.1 (quad)", "5.1"}

func readAC3(data []byte) *Audio {
	for len(data) >= 8 {
		i := bytes.Index(data, []byte{0x0b, 0x77})
		if i < 0 || len(data)-i < 8 {
			return nil
		}
		frame := data[i:]
		data = frame[2:]
		fscod, bitrate := frame[4]>>6, (frame[4]&63)>>1
		bsid := frame[5] >> 3
		if fscod >= 3 || int(bitrate) >= len(ac3Rates) || bsid > 10 {
			continue
		}
		mode := frame[6] >> 5
		// A/52 bsi() puts the LFE flag after mode-dependent mix fields.
		lfeBit := 4
		if mode&1 != 0 && mode != 1 {
			lfeBit -= 2
		}
		if mode&4 != 0 {
			lfeBit -= 2
		}
		if mode == 2 {
			lfeBit -= 2
		}
		layout := ac3Layouts[mode]
		if frame[6]&(1<<lfeBit) != 0 {
			layout = ac3LFELayouts[mode]
		}
		shift := max(bsid, 8) - 8
		return &Audio{
			SampleRate:    ac3SampleRates[fscod] >> shift,
			ChannelLayout: layout,
			HeaderBPS:     (ac3Rates[bitrate] * 1000) >> shift,
		}
	}
	return nil
}
