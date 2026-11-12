import { Standard } from "@/types/api";

export const STANDARD_LABEL: Record<Standard, string> = { atsc1: "ATSC 1.0", atsc3: "ATSC 3.0" };

export const mhz = (hz: number) => `${Math.round(hz / 1e6)} MHz`;

/** ATSC 1.0 TSID or ATSC 3.0 BSID as four hex digits. */
export const hexId = (n: number | null) => (n === null ? "—" : `0x${n.toString(16).padStart(4, "0")}`);

export const num = (v: number | null | undefined, digits = 1) =>
  v === null || v === undefined ? "—" : v.toFixed(digits);

export const rate = (bps: number) => (bps ? `${(bps / 1e6).toFixed(1)} Mb/s` : "—");

export function clock(ms: number, withDate = false): string {
  const d = new Date(ms);
  const t = d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  return withDate ? `${d.toLocaleDateString([], { month: "short", day: "numeric" })} ${t}` : t;
}

export function ago(iso: string | null, now = Date.now()): string {
  if (!iso) return "never";
  const s = Math.round((now - new Date(iso).getTime()) / 1000);
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.round(s / 60)}m ago`;
  if (s < 86400) return `${Math.round(s / 3600)}h ago`;
  return `${Math.round(s / 86400)}d ago`;
}

/** Orders virtual channels like "5.2" before "5.10" by comparing major and minor numerically. */
export function vchannelKey(vchannel: string): number {
  const [major = "0", minor = "0"] = vchannel.split(".");
  return Number(major) * 1000 + Number(minor);
}

/** A bitrate in Mb/s, or kb/s below 1 Mb/s so signaling-sized flows stay readable. */
export function bitrate(bps: number): string {
  if (bps >= 1e6) return `${(bps / 1e6).toFixed(2)} Mb/s`;
  return `${(bps / 1e3).toFixed(0)} kb/s`;
}
