import { ScanPoint } from "@/types/api";

/** Bars are drawn up from this power so weak channels still show as a sliver. */
export const SIGNAL_FLOOR_DBM = -100;

/** US broadcast RF channels covered by a band scan. */
export const RF_CHANNELS = Array.from({ length: 35 }, (_, i) => i + 2);

/**
 * One RF channel of the band chart. Each standard is its own series so it
 * gets its own color and legend entry; only the series matching what locked
 * holds a value, measured in dB above the floor. Channels the scan has not
 * reached yet have no point.
 */
export interface BandBar {
  rf: number;
  atsc1: number | null;
  atsc3: number | null;
  nolock: number | null;
  point: ScanPoint | null;
}

export function bandBars(points: ScanPoint[]): BandBar[] {
  const byRF = new Map(points.map((p) => [p.rfChannel, p]));
  return RF_CHANNELS.map((rf) => {
    const point = byRF.get(rf) ?? null;
    const bar: BandBar = { rf, atsc1: null, atsc3: null, nolock: null, point };
    if (point) {
      const height = Math.max(0, point.signalDbm - SIGNAL_FLOOR_DBM);
      bar[point.standard ?? "nolock"] = height;
    }
    return bar;
  });
}
