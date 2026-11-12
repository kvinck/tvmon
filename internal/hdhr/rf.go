package hdhr

// US broadcast (us-bcast) RF channels after the 2020 repack: VHF 2-13 and
// UHF 14-36. Frequencies are channel centers, which is what the device
// reports and accepts.
const (
	FirstRFChannel = 2
	LastRFChannel  = 36
)

// ChannelCenterHz returns the center frequency of a us-bcast RF channel.
func ChannelCenterHz(ch int) (int64, bool) {
	var lowerMHz int
	switch {
	case ch >= 2 && ch <= 4:
		lowerMHz = 54 + 6*(ch-2)
	case ch >= 5 && ch <= 6:
		lowerMHz = 76 + 6*(ch-5)
	case ch >= 7 && ch <= 13:
		lowerMHz = 174 + 6*(ch-7)
	case ch >= 14 && ch <= LastRFChannel:
		lowerMHz = 470 + 6*(ch-14)
	default:
		return 0, false
	}
	return int64(lowerMHz+3) * 1_000_000, true
}

// ChannelForHz returns the us-bcast RF channel whose center is freqHz.
func ChannelForHz(freqHz int64) (int, bool) {
	for ch := FirstRFChannel; ch <= LastRFChannel; ch++ {
		if c, _ := ChannelCenterHz(ch); c == freqHz {
			return ch, true
		}
	}
	return 0, false
}
