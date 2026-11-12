package monitor

import (
	"slices"
	"testing"

	"tvmon/internal/hdhr"
)

func TestPLPGroups(t *testing.T) {
	core := func(id, sfi int) hdhr.PLP { return hdhr.PLP{ID: id, Subframe: sfi, Layer: "core"} }
	enh := func(id, sfi int) hdhr.PLP { return hdhr.PLP{ID: id, Subframe: sfi, Layer: "enhanced"} }
	// Layouts reported by three real broadcasts, in the device's own order.
	cases := []struct {
		name string
		plps []hdhr.PLP
		want [][]int
	}{
		// LDM: enhanced PLP 1 needs core PLP 0; core PLP 16 must be alone
		// because selecting 0 and 16 together drops lock.
		{"LDM with extra core", []hdhr.PLP{core(0, 0), enh(1, 0), core(16, 0)}, [][]int{{0, 1}, {16}}},
		{"cores across subframes", []hdhr.PLP{core(0, 0), core(16, 0), core(1, 1)}, [][]int{{0}, {1}, {16}}},
		{"LDM pair only", []hdhr.PLP{core(0, 0), enh(1, 0)}, [][]int{{0, 1}}},
		// An enhanced PLP with no core in its subframe is still measured.
		{"orphan enhanced", []hdhr.PLP{core(0, 0), enh(3, 1)}, [][]int{{0}, {3}}},
	}
	for _, tc := range cases {
		got := plpGroups(tc.plps)
		if !slices.EqualFunc(got, tc.want, slices.Equal) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
