import { describe, expect, it } from "vitest";
import { bitrateRows, utcOffset } from "@/components/stations/signaling";
import { Signaling, SignalingFlow, SignalingService } from "@/types/api";

const service = (id: number, shortName: string, bps: number): SignalingService => ({
  id,
  major: 2,
  minor: id,
  shortName,
  category: "Linear A/V",
  protected: false,
  hidden: false,
  broadbandRequired: false,
  globalId: "",
  protocol: "ROUTE",
  sls: null,
  bps,
  groups: [],
});

const flow = (owner: SignalingFlow["owner"], bps: number): SignalingFlow => ({
  address: "239.0.0.1:5000",
  group: 0,
  bps,
  owner,
  serviceId: null,
  name: "",
});

const snapshot = (over: Partial<Signaling>): Signaling => ({
  captured: "2026-11-11T00:00:00Z",
  groups: [],
  bsid: null,
  services: [],
  systemTime: null,
  certificates: [],
  datacasts: [],
  flows: [],
  tables: [],
  errors: [],
  ...over,
});

describe("bitrateRows", () => {
  it("accounts for all captured traffic, largest owner first", () => {
    const rows = bitrateRows(
      snapshot({
        services: [service(1, "ONE", 3e6), service(2, "TWO", 5e6), service(3, "BB", 0)],
        datacasts: [{ name: "RTK", address: "239.255.54.103:6123", bps: 2e4 }],
        flows: [flow("signaling", 1e4), flow("signaling", 5e3), flow("unknown", 4e5), flow("service", 8e6)],
      }),
    );
    expect(rows).toEqual([
      { name: "2.2 TWO", bps: 5e6 },
      { name: "2.1 ONE", bps: 3e6 },
      { name: "Unattributed", bps: 4e5 },
      { name: "RTK", bps: 2e4 },
      { name: "Signaling (LLS)", bps: 1.5e4 },
    ]);
  });
});

describe("utcOffset", () => {
  it.each([
    ["-PT5H", "UTC−5:00"],
    ["PT5H30M", "UTC+5:30"],
    ["PT0S", "PT0S"],
  ])("formats %s", (input, want) => {
    expect(utcOffset(input)).toBe(want);
  });
});
