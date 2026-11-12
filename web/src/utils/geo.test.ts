import { describe, expect, it } from "vitest";
import { FCCSite, GeoPoint, Health, MapTransmitter, Station } from "@/types/api";
import { bearingText, distanceRings, mainSite, polarXY, towers } from "@/utils/geo";

function station(freqHz: number, health: Health | null): Station {
  const latest =
    health === null ? null : (
      {
        freqHz,
        time: "2026-11-01T00:00:00Z",
        tuner: 0,
        locked: true,
        signalDbm: -50,
        snrDb: 20,
        snrMinDb: 20,
        seqPct: 100,
        seqMinPct: 100,
        demodBps: 0,
        plps: [],
        health,
      }
    );
  return {
    freqHz,
    rfChannel: 0,
    standard: "atsc1",
    tsid: null,
    firstSeen: "2026-11-01T00:00:00Z",
    lastSeen: "2026-11-01T00:00:00Z",
    services: [],
    l1: null,
    latest,
    day: { samples: 0, good: 0, degraded: 0, failed: 0, snrDb: null, signalDbm: null, plps: [] },
    plpGroups: [],
  };
}

function site(callsign: string, point: GeoPoint, erpKw: number | null = null): FCCSite {
  return {
    facilityId: 0,
    callsign,
    service: "DTV",
    rfChannel: 0,
    city: "",
    state: "",
    tsid: null,
    atsc3: false,
    point,
    erpKw,
    haatM: null,
    distanceKm: null,
    bearingDeg: null,
  };
}

const tvHill = { lat: 39.3361, lon: -76.6494 };
// About 100 m from tvHill, as separately surveyed antennas on one tower are.
const tvHillNeighbor = { lat: 39.337, lon: -76.6494 };
const booster = { lat: 39.4029, lon: -76.603 };

describe("towers", () => {
  it("draws stations sharing a tower as one marker showing the worst health", () => {
    const transmitters: MapTransmitter[] = [
      { freqHz: 1, sites: [site("WBBB", tvHill)] },
      { freqHz: 2, sites: [site("WAAA", tvHillNeighbor)] },
    ];
    const got = towers(transmitters, [station(1, "good"), station(2, "degraded")]);
    expect(got).toHaveLength(1);
    expect(got[0]!.entries.map((e) => e.site.callsign)).toEqual(["WAAA", "WBBB"]);
    expect(got[0]!.health).toBe("degraded");
  });

  it("draws each site of a single frequency network at its own tower", () => {
    const transmitters = [{ freqHz: 1, sites: [site("WNUV", tvHill), site("WNUV", booster)] }];
    const got = towers(transmitters, [station(1, null)]);
    expect(got.map((t) => t.point)).toEqual([tvHill, booster]);
    expect(got.map((t) => t.health)).toEqual([null, null]);
  });
});

describe("mainSite", () => {
  it("picks the highest power site, ranking unlisted power lowest", () => {
    const main = site("main", tvHill, 750);
    expect(mainSite([site("unlisted", booster), site("booster", booster, 7), main])).toBe(main);
  });
});

describe("polarXY", () => {
  it("puts north up and east right in SVG coordinates", () => {
    const east = polarXY(90, 10);
    const south = polarXY(180, 10);
    expect(east.x).toBeCloseTo(10);
    expect(east.y).toBeCloseTo(0);
    expect(south.x).toBeCloseTo(0);
    expect(south.y).toBeCloseTo(10);
  });
});

describe("bearingText", () => {
  it("rounds to the nearest degree and compass point, wrapping at north", () => {
    expect(bearingText(123.4)).toBe("123° SE");
    expect(bearingText(359.6)).toBe("0° N");
  });
});

describe("distanceRings", () => {
  it.each([
    [65, [20, 40, 60, 80]],
    [8, [5, 10]],
    [0, [5]],
    [290, [100, 200, 300]],
  ])("covers %d km with at most four round rings", (maxKm, want) => {
    expect(distanceRings(maxKm)).toEqual(want);
  });
});
