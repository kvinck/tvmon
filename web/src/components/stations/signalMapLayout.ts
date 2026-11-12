import { Edge, Node } from "@xyflow/react";
import { CSSProperties } from "react";
import { Signaling, Station } from "@/types/api";

export interface RFNodeData extends Record<string, unknown> {
  title: string;
  detail: string;
}

export interface GroupPLP {
  id: number;
  /** Modulation and code rate, or "" when the PLP is not in the latest sample. */
  detail: string;
  locked: boolean | null;
}

export interface GroupNodeData extends Record<string, unknown> {
  plps: GroupPLP[];
  bps: number;
  error: string;
}

export interface OwnerNodeData extends Record<string, unknown> {
  name: string;
  kind: "service" | "datacast";
  bps: number;
  protected: boolean;
  hidden: boolean;
  broadbandRequired: boolean;
  /** Listed in signaling but no broadcast traffic was captured. */
  idle: boolean;
}

export type RFNode = Node<RFNodeData, "rf">;
export type GroupNode = Node<GroupNodeData, "plpGroup">;
export type OwnerNode = Node<OwnerNodeData, "owner">;
export type MapNode = RFNode | GroupNode | OwnerNode;

export interface SignalMap {
  nodes: MapNode[];
  edges: Edge[];
  height: number;
}

const COLUMN_X = { rf: 0, group: 280, owner: 640 };
const GAP = 16;
const RF_HEIGHT = 72;
const OWNER_HEIGHT = 60;
const groupHeight = (plps: number) => 40 + plps * 28;

const MIN_EDGE = 1.5;
const MAX_EDGE = 6;

interface GroupSource {
  plps: number[];
  bps: number;
  error: string;
}

const groupId = (i: number) => `group-${i}`;
const serviceNodeId = (id: number) => `service-${id}`;
const datacastNodeId = (address: string) => `datacast-${address}`;

/**
 * Lays out how a station's RF channel carries its PLP selections and how
 * each selection carries services and datacasts, in three columns. Edges to
 * services and datacasts come from the traffic actually captured in each
 * selection, so a service listed in signaling but not broadcast has none.
 */
export function buildSignalMap(station: Station, snapshot: Signaling | null, edgeColor: string): SignalMap {
  const latest = new Map((station.latest?.plps ?? []).map((p) => [p.id, p]));
  let groups: GroupSource[] = station.plpGroups.map((plps) => ({ plps, bps: 0, error: "" }));
  if (snapshot) groups = snapshot.groups;

  const nodes: MapNode[] = [];
  const edges: Edge[] = [];

  let y = 0;
  const groupNodes: GroupNode[] = groups.map((g, i) => {
    const node: GroupNode = {
      id: groupId(i),
      type: "plpGroup",
      position: { x: COLUMN_X.group, y },
      data: {
        bps: g.bps,
        error: g.error,
        plps: g.plps.map((id) => {
          const p = latest.get(id);
          return {
            id,
            detail: p ? `${p.modulation.toUpperCase()} ${p.codeRate}` : "",
            locked: p?.locked ?? null,
          };
        }),
      },
    };
    y += groupHeight(Math.max(1, g.plps.length)) + GAP;
    return node;
  });
  const groupsHeight = Math.max(0, y - GAP);

  // Sum each owner's traffic per selection; one edge per (selection, owner).
  const traffic = new Map<string, { group: number; owner: string; bps: number }>();
  for (const f of snapshot?.flows ?? []) {
    let owner: string | null = null;
    if (f.owner === "service" && f.serviceId !== null) owner = serviceNodeId(f.serviceId);
    if (f.owner === "datacast") owner = datacastNodeId(f.address);
    if (owner === null) continue;
    const key = `${f.group}>${owner}`;
    const t = traffic.get(key) ?? { group: f.group, owner, bps: 0 };
    t.bps += f.bps;
    traffic.set(key, t);
  }
  const fed = new Set([...traffic.values()].map((t) => t.owner));

  const services = (snapshot?.services ?? []).toSorted((a, b) => a.major - b.major || a.minor - b.minor);
  const owners: OwnerNode[] = [
    ...services.map((s): OwnerNode => ({
      id: serviceNodeId(s.id),
      type: "owner",
      position: { x: COLUMN_X.owner, y: 0 },
      data: {
        name: `${s.major}.${s.minor} ${s.shortName}`,
        kind: "service",
        bps: s.bps,
        protected: s.protected,
        hidden: s.hidden,
        broadbandRequired: s.broadbandRequired,
        idle: !fed.has(serviceNodeId(s.id)),
      },
    })),
    ...(snapshot?.datacasts ?? []).map((d): OwnerNode => ({
      id: datacastNodeId(d.address),
      type: "owner",
      position: { x: COLUMN_X.owner, y: 0 },
      data: {
        name: d.name || d.address,
        kind: "datacast",
        bps: d.bps,
        protected: false,
        hidden: false,
        broadbandRequired: false,
        idle: !fed.has(datacastNodeId(d.address)),
      },
    })),
  ];
  // Owners with traffic first, keeping channel order; signaled-only ones below.
  const ordered = [...owners.filter((o) => !o.data.idle), ...owners.filter((o) => o.data.idle)];
  ordered.forEach((o, i) => {
    o.position = { x: COLUMN_X.owner, y: i * (OWNER_HEIGHT + GAP) };
  });
  const ownersHeight = Math.max(0, ordered.length * (OWNER_HEIGHT + GAP) - GAP);

  // Center each column on the tallest one.
  const height = Math.max(RF_HEIGHT, groupsHeight, ownersHeight);
  const center = (nodes: MapNode[], columnHeight: number) => {
    for (const n of nodes) n.position = { x: n.position.x, y: n.position.y + (height - columnHeight) / 2 };
  };
  center(groupNodes, groupsHeight);
  center(ordered, ownersHeight);
  const rf: RFNode = {
    id: "rf",
    type: "rf",
    position: { x: COLUMN_X.rf, y: (height - RF_HEIGHT) / 2 },
    data: {
      title: `RF ${station.rfChannel}`,
      detail: station.latest ? `${station.latest.snrDb.toFixed(1)} dB SNR` : "No recent sample",
    },
  };
  nodes.push(rf, ...groupNodes, ...ordered);

  const maxBps = Math.max(1, ...groups.map((g) => g.bps));
  const width = (bps: number) => MIN_EDGE + (MAX_EDGE - MIN_EDGE) * Math.min(1, bps / maxBps);
  groups.forEach((g, i) => {
    let style: CSSProperties = { stroke: edgeColor, strokeWidth: width(g.bps) };
    if (g.error) style = { stroke: "var(--mantine-color-dimmed)", strokeDasharray: "4 4", strokeWidth: MIN_EDGE };
    edges.push({ id: `rf>${groupId(i)}`, source: "rf", target: groupId(i), style });
  });
  for (const t of traffic.values()) {
    edges.push({
      id: `${groupId(t.group)}>${t.owner}`,
      source: groupId(t.group),
      target: t.owner,
      style: { stroke: edgeColor, strokeWidth: width(t.bps) },
    });
  }
  return { nodes, edges, height };
}
