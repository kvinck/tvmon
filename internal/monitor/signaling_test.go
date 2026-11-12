package monitor

import (
	"testing"

	"tvmon/internal/hdhr"
)

func TestDecodedSkipsOnlyGroupsSeenFailing(t *testing.T) {
	yes, no := true, false
	plp := func(id int, locked *bool) hdhr.PLP { return hdhr.PLP{ID: id, Locked: locked} }
	cases := []struct {
		name  string
		plps  []hdhr.PLP
		group []int
		want  bool
	}{
		{"all failed", []hdhr.PLP{plp(0, &no), plp(1, &no)}, []int{0, 1}, false},
		{"one of the group decoded", []hdhr.PLP{plp(0, &yes), plp(1, &no)}, []int{0, 1}, true},
		{"never selected, so unknown", []hdhr.PLP{plp(16, nil)}, []int{16}, true},
		{"failure elsewhere does not count", []hdhr.PLP{plp(0, &no), plp(16, &yes)}, []int{16}, true},
		{"no sample yet", nil, nil, true},
	}
	for _, tc := range cases {
		if got := decoded(tc.plps, tc.group); got != tc.want {
			t.Errorf("%s: decoded = %v, want %v", tc.name, got, tc.want)
		}
	}
}
