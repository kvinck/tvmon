import { describe, expect, it } from "vitest";
import { ScanPoint } from "@/types/api";
import { bandBars, SIGNAL_FLOOR_DBM } from "@/utils/band";

const point = (rfChannel: number, standard: ScanPoint["standard"], signalDbm: number): ScanPoint => ({
  rfChannel,
  freqHz: 0,
  standard,
  signalDbm,
  snrDb: 0,
});

describe("bandBars", () => {
  it("keeps every RF channel on the axis while a scan is partway through", () => {
    const bars = bandBars([point(2, null, -80)]);
    expect(bars.map((b) => b.rf)).toEqual(Array.from({ length: 35 }, (_, i) => i + 2));
    const unscanned = bars.find((b) => b.rf === 36);
    expect(unscanned).toMatchObject({ atsc1: null, atsc3: null, nolock: null, point: null });
  });

  it("puts each channel's power above the floor into the series of the standard that locked", () => {
    const bars = bandBars([point(25, "atsc1", -40), point(33, "atsc3", -55), point(7, null, -49)]);
    expect(bars.find((b) => b.rf === 25)).toMatchObject({ atsc1: -40 - SIGNAL_FLOOR_DBM, atsc3: null, nolock: null });
    expect(bars.find((b) => b.rf === 33)).toMatchObject({ atsc1: null, atsc3: -55 - SIGNAL_FLOOR_DBM, nolock: null });
    expect(bars.find((b) => b.rf === 7)).toMatchObject({ atsc1: null, atsc3: null, nolock: -49 - SIGNAL_FLOOR_DBM });
  });

  it("draws power below the floor as an empty bar rather than a negative one", () => {
    expect(bandBars([point(10, null, -110)]).find((b) => b.rf === 10)?.nolock).toBe(0);
  });
});
