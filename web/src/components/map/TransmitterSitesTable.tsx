import { Text } from "@mantine/core";
import { createColumnHelper, getCoreRowModel, getSortedRowModel, useReactTable } from "@tanstack/react-table";
import { useNavigate } from "react-router-dom";
import { HEALTH_RANK, HealthBadge, StandardBadge } from "@/components/Badges";
import DataTable from "@/components/DataTable";
import { Meter } from "@/components/Meters";
import { usePersistedSorting } from "@/hooks/usePersistedSorting";
import { FCCSite, Station } from "@/types/api";
import { mhz, num } from "@/utils/format";
import { bearingText } from "@/utils/geo";

export interface SiteRow {
  station: Station;
  /** The matched facility's highest power site; null when nothing matched. */
  site: FCCSite | null;
  siteCount: number;
}

const col = createColumnHelper<SiteRow>();

const dash = (
  <Text span size="sm" c="dimmed">
    —
  </Text>
);

const columns = [
  col.accessor((r) => r.site?.callsign, {
    id: "station",
    header: "Station",
    sortUndefined: "last",
    cell: ({ row }) => {
      const { site, siteCount } = row.original;
      if (!site) {
        return (
          <Text span size="sm" c="dimmed">
            No FCC match
          </Text>
        );
      }
      return (
        <Text span size="sm" style={{ whiteSpace: "nowrap" }}>
          <strong>{site.callsign}</strong>{" "}
          <Text span size="sm" c="dimmed">
            {site.city}, {site.state}
            {siteCount > 1 && ` · ${siteCount} sites`}
          </Text>
        </Text>
      );
    },
  }),
  col.accessor((r) => r.station.rfChannel, {
    id: "rf",
    header: "RF",
    cell: ({ row }) => (
      <Text span size="sm" style={{ whiteSpace: "nowrap" }}>
        <strong>{row.original.station.rfChannel}</strong>{" "}
        <Text span c="dimmed" size="sm">
          {mhz(row.original.station.freqHz)}
        </Text>
      </Text>
    ),
  }),
  col.accessor((r) => r.station.standard, {
    id: "standard",
    header: "Standard",
    cell: ({ getValue }) => <StandardBadge standard={getValue()} />,
  }),
  col.accessor((r) => (r.station.latest ? HEALTH_RANK[r.station.latest.health] : undefined), {
    id: "health",
    header: "Health",
    sortUndefined: "last",
    sortDescFirst: true,
    cell: ({ row }) =>
      row.original.station.latest ? <HealthBadge health={row.original.station.latest.health} /> : dash,
  }),
  col.accessor((r) => r.station.latest?.signalDbm, {
    id: "signal",
    header: "Signal",
    sortUndefined: "last",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ getValue }) => <Meter value={getValue()} min={-90} max={-10} unit="dBm" digits={0} />,
  }),
  col.accessor((r) => r.site?.distanceKm ?? undefined, {
    id: "distance",
    header: "Distance",
    sortUndefined: "last",
    meta: { numeric: true },
    cell: ({ getValue }) => {
      const km = getValue();
      return km === undefined ? dash : `${num(km)} km`;
    },
  }),
  col.accessor((r) => r.site?.bearingDeg ?? undefined, {
    id: "bearing",
    header: "Bearing",
    sortUndefined: "last",
    meta: { numeric: true },
    cell: ({ getValue }) => {
      const deg = getValue();
      return deg === undefined ? dash : bearingText(deg);
    },
  }),
  col.accessor((r) => r.site?.erpKw ?? undefined, {
    id: "erp",
    header: "ERP",
    sortUndefined: "last",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ getValue }) => {
      const kw = getValue();
      return kw === undefined ? dash : `${kw} kW`;
    },
  }),
  col.accessor((r) => r.site?.haatM ?? undefined, {
    id: "haat",
    header: "HAAT",
    sortUndefined: "last",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ getValue }) => {
      const m = getValue();
      return m === undefined ? dash : `${Math.round(m)} m`;
    },
  }),
];

/** Every received transmitter with its matched FCC site; rows open the station. */
export default function TransmitterSitesTable({ rows }: { rows: SiteRow[] }) {
  const navigate = useNavigate();
  const [sorting, setSorting] = usePersistedSorting("map", [{ id: "distance", desc: false }]);
  const table = useReactTable({
    data: rows,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getRowId: (r) => String(r.station.freqHz),
  });
  const open = (freqHz: number) => void navigate(`/stations/${freqHz}`);
  return (
    <DataTable
      table={table}
      minWidth={1000}
      emptyMessage="No transmitters yet. Run a band scan."
      rowProps={(row) => ({
        tabIndex: 0,
        style: { cursor: "pointer" },
        onClick: () => open(row.original.station.freqHz),
        onKeyDown: (e) => {
          if (e.key === "Enter") open(row.original.station.freqHz);
        },
      })}
    />
  );
}
