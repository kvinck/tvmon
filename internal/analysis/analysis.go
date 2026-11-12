// Package analysis derives reception health and statistics from samples.
package analysis

import (
	"cmp"
	"slices"

	"tvmon/internal/store"
)

type Health string

const (
	// Good: everything selected decoded without errors.
	Good Health = "good"
	// Degraded: decoding, but with symbol errors or some PLPs failing.
	Degraded Health = "degraded"
	// Failed: no demodulator lock, or no selected PLP decoded.
	Failed Health = "failed"
)

// SampleHealth rates one sample. An ATSC 3.0 tuner can report physical-layer
// lock while none of its PLPs decode (SNR below the PLP's modulation and
// coding threshold), so when PLPs were measured their decode status alone
// decides health; the device's symbol error quality is only meaningful for
// ATSC 1.0.
func SampleHealth(s store.Sample) Health {
	if !s.Locked {
		return Failed
	}
	selected, locked := 0, 0
	for _, p := range s.PLPs {
		if p.Locked == nil {
			continue
		}
		selected++
		if *p.Locked {
			locked++
		}
	}
	switch {
	case selected > 0 && locked == 0:
		return Failed
	case selected > 0 && locked < selected:
		return Degraded
	case selected == 0 && s.SEQMinPct < 100:
		return Degraded
	default:
		return Good
	}
}

type Range struct {
	Min float64 `json:"min"`
	Avg float64 `json:"avg"`
	Max float64 `json:"max"`
}

// PLPSummary brackets the SNR at which a PLP decodes, from observed samples:
// the PLP's decoding threshold lies between MaxFailSNR and MinLockSNR.
type PLPSummary struct {
	ID         int      `json:"id"`
	Modulation string   `json:"modulation"`
	CodeRate   string   `json:"codeRate"`
	Selected   int      `json:"selected"`
	Locked     int      `json:"locked"`
	MinLockSNR *float64 `json:"minLockSnrDb"`
	MaxFailSNR *float64 `json:"maxFailSnrDb"`
}

type Summary struct {
	Samples  int `json:"samples"`
	Good     int `json:"good"`
	Degraded int `json:"degraded"`
	Failed   int `json:"failed"`
	// SNR and Signal cover samples with demodulator lock; nil when none.
	SNR    *Range       `json:"snrDb"`
	Signal *Range       `json:"signalDbm"`
	PLPs   []PLPSummary `json:"plps"`
}

func Summarize(samples []store.Sample) Summary {
	sum := Summary{Samples: len(samples), PLPs: []PLPSummary{}}
	var snrs, signals []float64
	plps := map[int]*PLPSummary{}
	for _, s := range samples {
		switch SampleHealth(s) {
		case Good:
			sum.Good++
		case Degraded:
			sum.Degraded++
		case Failed:
			sum.Failed++
		}
		if s.Locked {
			snrs = append(snrs, s.SNRdB)
			signals = append(signals, s.SignalDBm)
		}
		for _, p := range s.PLPs {
			ps, ok := plps[p.ID]
			if !ok {
				ps = &PLPSummary{ID: p.ID}
				plps[p.ID] = ps
			}
			// The most recent modulation and coding wins if the broadcaster changed it.
			ps.Modulation, ps.CodeRate = p.Modulation, p.CodeRate
			if p.Locked == nil {
				continue
			}
			ps.Selected++
			snr := s.SNRdB
			if *p.Locked {
				ps.Locked++
				if ps.MinLockSNR == nil || snr < *ps.MinLockSNR {
					ps.MinLockSNR = &snr
				}
			} else if ps.MaxFailSNR == nil || snr > *ps.MaxFailSNR {
				ps.MaxFailSNR = &snr
			}
		}
	}
	sum.SNR = rangeOf(snrs)
	sum.Signal = rangeOf(signals)
	for _, ps := range plps {
		sum.PLPs = append(sum.PLPs, *ps)
	}
	slices.SortFunc(sum.PLPs, func(a, b PLPSummary) int { return cmp.Compare(a.ID, b.ID) })
	return sum
}

func rangeOf(v []float64) *Range {
	if len(v) == 0 {
		return nil
	}
	r := Range{Min: v[0], Max: v[0]}
	total := 0.0
	for _, x := range v {
		r.Min = min(r.Min, x)
		r.Max = max(r.Max, x)
		total += x
	}
	r.Avg = total / float64(len(v))
	return &r
}
