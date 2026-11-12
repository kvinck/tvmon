package hdhr

import (
	"encoding/base64"
	"testing"
)

// The blobs are /tuner<n>/l1detail values captured from two real ATSC 3.0
// broadcasts. Their plpinfo showed PLPs in one subframe (539 MHz) and in two
// subframes (587 MHz), which L1-Basic must agree with. L1-Basic also declares
// the L1-Detail length, which must account for every byte after it.
func TestDecodeL1Detail(t *testing.T) {
	cases := []struct {
		name          string
		b64           string
		wantSubframes int
	}{
		{"539MHz", "BiqIAAALQHQAIkYGYvEn////////AAAAABDV6iFlKxKebF1hAQAAAARSuIEHRMhwGLAGgAAACKVxAmqO0lCkAIpXEAP0gAAIYAAAMACwHxOlWT8=", 1},
		{"587MHz", "DjYwAABAAICABuAAwIhH////////AAAAABDV6iAoHFzDUgfwQIAAAABhjwAUwIJIJJAAYY8AA/SAAEAAAAABDBKGdMkgAgAAAAOdfQE5ggdAdAEOf3iZ4Ms=", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := base64.StdEncoding.DecodeString(tc.b64)
			if err != nil {
				t.Fatal(err)
			}
			l, err := DecodeL1Detail(tc.b64)
			if err != nil {
				t.Fatal(err)
			}
			if l.NumSubframes != tc.wantSubframes {
				t.Errorf("subframes = %d, want %d", l.NumSubframes, tc.wantSubframes)
			}
			if l.L1DetailBytes != len(raw)-l1BasicBytes {
				t.Errorf("L1-Detail size = %d, want %d", l.L1DetailBytes, len(raw)-l1BasicBytes)
			}
		})
	}
}

func TestDecodeL1BasicRejectsShortInput(t *testing.T) {
	if _, err := DecodeL1Basic(make([]byte, 24)); err == nil {
		t.Error("expected error for truncated L1-Basic")
	}
}
