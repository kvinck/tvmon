import { HEALTH_RANK } from "@/components/Badges";
import { FCCSite, GeoPoint, Health, MapTransmitter, Station } from "@/types/api";

const EARTH_RADIUS_KM = 6371.0088;

const radians = (deg: number) => (deg * Math.PI) / 180;

/** Great-circle distance between two points. */
export function distanceKm(a: GeoPoint, b: GeoPoint): number {
  const dLat = radians(b.lat - a.lat);
  const dLon = radians(b.lon - a.lon);
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(radians(a.lat)) * Math.cos(radians(b.lat)) * Math.sin(dLon / 2) ** 2;
  return 2 * EARTH_RADIUS_KM * Math.asin(Math.sqrt(h));
}

/** Sites closer together than this share a tower and are drawn as one marker. */
const SAME_TOWER_KM = 0.25;

export interface TowerEntry {
  station: Station;
  site: FCCSite;
}

/** Transmitting antennas at one place, possibly for several stations. */
export interface Tower {
  point: GeoPoint;
  distanceKm: number | null;
  bearingDeg: number | null;
  /** Sorted by callsign. */
  entries: TowerEntry[];
  /** The worst latest health of its stations; null when none has a recent sample. */
  health: Health | null;
}

/**
 * Groups the matched sites of received transmitters by tower, so stations
 * sharing one appear as a single marker rather than stacked on each other.
 */
export function towers(transmitters: MapTransmitter[], stations: Station[]): Tower[] {
  const byFreq = new Map(stations.map((s) => [s.freqHz, s]));
  const sites: Tower[] = [];
  for (const tx of transmitters) {
    const station = byFreq.get(tx.freqHz);
    if (!station) continue;
    for (const site of tx.sites) {
      sites.push({
        point: site.point,
        distanceKm: site.distanceKm,
        bearingDeg: site.bearingDeg,
        entries: [{ station, site }],
        health: station.latest?.health ?? null,
      });
    }
  }
  return mergeTowers(sites, (a, b) => distanceKm(a.point, b.point) < SAME_TOWER_KM);
}

/**
 * Merges each tower into the first earlier one that it is together with,
 * keeping that one's position and the worse health of the two.
 */
export function mergeTowers(list: Tower[], together: (a: Tower, b: Tower) => boolean): Tower[] {
  const out: Tower[] = [];
  for (const tower of list) {
    const into = out.find((t) => together(t, tower));
    if (!into) {
      out.push({ ...tower, entries: [...tower.entries] });
      continue;
    }
    into.entries.push(...tower.entries);
    into.entries.sort((a, b) => a.site.callsign.localeCompare(b.site.callsign));
    if (tower.health && (into.health === null || HEALTH_RANK[tower.health] < HEALTH_RANK[into.health])) {
      into.health = tower.health;
    }
  }
  return out;
}

/** The site that serves most viewers: the highest power one. */
export function mainSite(sites: FCCSite[]): FCCSite | null {
  let best: FCCSite | null = null;
  for (const site of sites) {
    if (!best || (site.erpKw ?? 0) > (best.erpKw ?? 0)) best = site;
  }
  return best;
}

const COMPASS = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"] as const;

/** A bearing as degrees with its nearest of eight compass points, like "123° SE". */
export function bearingText(deg: number): string {
  return `${Math.round(deg) % 360}° ${COMPASS[Math.round(deg / 45) % 8]}`;
}

/** SVG coordinates on a polar plot with north up and east right. */
export function polarXY(bearingDeg: number, radius: number): { x: number; y: number } {
  const t = radians(bearingDeg);
  return { x: radius * Math.sin(t), y: -radius * Math.cos(t) };
}

const LARGEST_STEP_KM = 200;
const RING_STEPS_KM = [5, 10, 20, 25, 50, 100, LARGEST_STEP_KM];
const MAX_RINGS = 4;

/** Distance rings for a polar plot: a round step and enough rings to reach maxKm. */
export function distanceRings(maxKm: number): number[] {
  const step = RING_STEPS_KM.find((s) => maxKm <= s * MAX_RINGS) ?? LARGEST_STEP_KM;
  const count = Math.max(1, Math.ceil(maxKm / step));
  return Array.from({ length: count }, (_, i) => (i + 1) * step);
}
