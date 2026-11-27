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
		got := PLPGroups(tc.plps)
		if !slices.EqualFunc(got, tc.want, slices.Equal) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestKeepsReserve(t *testing.T) {
	// A FLEX 4K: tuners 0 and 1 receive ATSC 3.0, 2 and 3 only ATSC 1.0.
	flex := func(reserve1, reserve3 int) *Monitor {
		return &Monitor{tunerCount: 4, atsc3Tuners: map[int]bool{0: true, 1: true}, reserve1: reserve1, reserve3: reserve3}
	}
	cases := []struct {
		name     string
		m        *Monitor
		take     int
		idle     []int
		want     bool
		describe string
	}{
		{"no reserve", flex(0, 0), 3, nil, true, "takes the last idle tuner"},
		{"ATSC 1.0 spare left", flex(1, 0), 2, []int{3}, true, "leaves tuner 3"},
		{"last ATSC 1.0 spare", flex(1, 0), 3, nil, false, "would leave no tuner"},
		{"ATSC 3.0 tuner counts for 1.0", flex(1, 1), 2, []int{0}, true, "leaves tuner 0 for either standard"},
		{"last ATSC 3.0 spare", flex(0, 1), 0, []int{2, 3}, false, "would leave no ATSC 3.0 tuner"},
		{"ATSC 3.0 spare left", flex(0, 1), 0, []int{1}, true, "leaves tuner 1"},
		// Holding back a 1.0-only tuner would not free an ATSC 3.0 tuner.
		{"3.0 reserve already gone", flex(0, 1), 2, []int{3}, true, "a DVR holds both ATSC 3.0 tuners"},
	}
	for _, tc := range cases {
		if got := tc.m.keepsReserve(tc.take, tc.idle); got != tc.want {
			t.Errorf("%s: taking tuner %d (%s) = %v, want %v", tc.name, tc.take, tc.describe, got, tc.want)
		}
	}
}
