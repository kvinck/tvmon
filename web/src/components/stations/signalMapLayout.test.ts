import { describe, expect, it } from "vitest";
import { buildSignalMap, OwnerNode } from "@/components/stations/signalMapLayout";
import { Signaling, SignalingFlow, SignalingService, Station } from "@/types/api";

const station: Station = {
  freqHz: 539000000,
  rfChannel: 25,
  standard: "atsc3",
  tsid: 0x580,
  firstSeen: "2026-11-01T00:00:00Z",
  lastSeen: "2026-11-11T00:00:00Z",
  services: [],
  l1: null,
  latest: null,
  day: { samples: 0, good: 0, degraded: 0, failed: 0, snrDb: null, signalDbm: null, plps: [] },
  plpGroups: [[0, 1], [16]],
};

const service = (id: number, over: Partial<SignalingService> = {}): SignalingService => ({
  id,
  major: 2,
  minor: id,
  shortName: `S${id}`,
  category: "Linear A/V",
  protected: false,
  hidden: false,
  broadbandRequired: false,
  globalId: "",
  protocol: "ROUTE",
  sls: null,
  bps: 0,
  groups: [],
  ...over,
});

const flow = (over: Partial<SignalingFlow>): SignalingFlow => ({
  address: "239.0.0.1:5000",
  group: 0,
  bps: 1e6,
  owner: "service",
  serviceId: null,
  name: "",
  ...over,
});

const snapshot: Signaling = {
  captured: "2026-11-11T00:00:00Z",
  groups: [
    { plps: [0, 1], seconds: 5, bps: 4e6, error: "" },
    { plps: [16], seconds: 0, bps: 0, error: "807 No Video Data" },
  ],
  bsid: 0x580,
  services: [service(1), service(2), service(3, { broadbandRequired: true })],
  systemTime: null,
  certificates: [],
  datacasts: [{ name: "RTK", address: "239.255.54.103:6123", bps: 3e4 }],
  flows: [
    flow({ serviceId: 1, address: "239.0.0.1:5000", bps: 2e6 }),
    flow({ serviceId: 1, address: "239.0.0.1:5001", bps: 1e6 }),
    flow({ serviceId: 2, address: "239.0.0.2:5000", bps: 0.5e6 }),
    flow({ owner: "datacast", address: "239.255.54.103:6123", bps: 3e4 }),
    flow({ owner: "signaling", address: "224.0.23.60:4937", bps: 1e4 }),
    flow({ owner: "unknown", address: "239.9.9.9:1", bps: 1e3 }),
  ],
  tables: [],
  errors: [],
};

describe("buildSignalMap", () => {
  it("connects each PLP selection to the services and datacasts whose traffic it carried", () => {
    const { edges } = buildSignalMap(station, snapshot, "orange");
    const links = edges.map((e) => `${e.source} > ${e.target}`).toSorted();
    expect(links).toEqual(
      [
        "rf > group-0",
        "rf > group-1",
        "group-0 > service-1",
        "group-0 > service-2",
        "group-0 > datacast-239.255.54.103:6123",
      ].toSorted(),
    );
  });

  it("marks services without captured traffic as idle and lists them after active ones", () => {
    const { nodes } = buildSignalMap(station, snapshot, "orange");
    const owners = nodes
      .filter((n): n is OwnerNode => n.type === "owner")
      .toSorted((a, b) => a.position.y - b.position.y)
      .map((n) => [n.id, n.data.idle]);
    expect(owners).toEqual([
      ["service-1", false],
      ["service-2", false],
      ["datacast-239.255.54.103:6123", false],
      ["service-3", true],
    ]);
  });

  it("shows the station's PLP selections before signaling is read", () => {
    const { nodes, edges } = buildSignalMap(station, null, "orange");
    expect(nodes.map((n) => n.id)).toEqual(["rf", "group-0", "group-1"]);
    expect(edges).toHaveLength(2);
  });
});
