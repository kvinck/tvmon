import { Signaling } from "@/types/api";

export interface BitrateRow {
  name: string;
  bps: number;
}

/**
 * The station's traffic split by owner: each service and datacast with
 * traffic, then signaling and unattributed flows as one row each, largest
 * first. The rows add up to everything captured.
 */
export function bitrateRows(snapshot: Signaling): BitrateRow[] {
  const rows: BitrateRow[] = [];
  for (const s of snapshot.services) {
    if (s.bps > 0) rows.push({ name: `${s.major}.${s.minor} ${s.shortName}`, bps: s.bps });
  }
  for (const d of snapshot.datacasts) {
    if (d.bps > 0) rows.push({ name: d.name || d.address, bps: d.bps });
  }
  const sum = (owner: string) => snapshot.flows.filter((f) => f.owner === owner).reduce((total, f) => total + f.bps, 0);
  const signaling = sum("signaling");
  if (signaling > 0) rows.push({ name: "Signaling (LLS)", bps: signaling });
  const unknown = sum("unknown");
  if (unknown > 0) rows.push({ name: "Unattributed", bps: unknown });
  return rows.sort((a, b) => b.bps - a.bps);
}

/** A UTC offset given as an XML duration such as "-PT5H" or "PT5H30M", as "UTC−5:00". */
export function utcOffset(duration: string): string {
  const m = /^(-)?PT(?:(\d+)H)?(?:(\d+)M)?$/.exec(duration);
  if (!m) return duration;
  const sign = m[1] ? "−" : "+";
  const minutes = (m[3] ?? "0").padStart(2, "0");
  return `UTC${sign}${m[2] ?? "0"}:${minutes}`;
}
