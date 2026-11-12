import { Badge, Group, Text } from "@mantine/core";
import { createColumnHelper, getCoreRowModel, getSortedRowModel, useReactTable } from "@tanstack/react-table";
import { HealthBadge, StandardBadge } from "@/components/Badges";
import DataTable from "@/components/DataTable";
import { DecodeBar, Meter } from "@/components/Meters";
import { usePersistedSorting } from "@/hooks/usePersistedSorting";
import { Health, Station } from "@/types/api";
import { ago, hexId, mhz, num, rate, vchannelKey } from "@/utils/format";

const HEALTH_RANK: Record<Health, number> = { failed: 0, degraded: 1, good: 2 };

const col = createColumnHelper<Station>();

// Accessors return undefined for values a station does not have yet, so that
// sortUndefined keeps them at the bottom in either direction. Measurements
// sort best-first on the first click.
const columns = [
  col.accessor("rfChannel", {
    id: "rf",
    header: "RF",
    cell: ({ row }) => (
      <Text span size="sm" style={{ whiteSpace: "nowrap" }}>
        <strong>{row.original.rfChannel}</strong>{" "}
        <Text span c="dimmed" size="sm">
          {mhz(row.original.freqHz)}
        </Text>
      </Text>
    ),
  }),
  col.accessor("standard", {
    header: "Standard",
    cell: ({ getValue }) => <StandardBadge standard={getValue()} />,
  }),
  col.accessor((s) => s.tsid ?? undefined, {
    id: "tsid",
    header: "TSID / BSID",
    sortUndefined: "last",
    cell: ({ row }) => hexId(row.original.tsid),
  }),
  col.accessor((s) => (s.services[0] ? vchannelKey(s.services[0].vchannel) : undefined), {
    id: "channels",
    header: "Channels",
    sortUndefined: "last",
    cell: ({ row }) =>
      row.original.services.length ?
        <Group gap={4}>
          {row.original.services.map((s) => (
            <Badge key={s.program} variant="default" tt="none" fw={500} title={`program ${s.program}`}>
              {s.vchannel} {s.name}
              {s.encrypted && " · DRM"}
            </Badge>
          ))}
        </Group>
      : <Text span size="sm" c="dimmed">
          none decoded
        </Text>,
  }),
  col.accessor((s) => s.latest?.signalDbm, {
    id: "signal",
    header: "Signal",
    sortUndefined: "last",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ getValue }) => <Meter value={getValue()} min={-90} max={-10} unit="dBm" digits={0} />,
  }),
  col.accessor((s) => (s.latest?.locked ? s.latest.snrDb : undefined), {
    id: "snr",
    header: "SNR",
    sortUndefined: "last",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ getValue }) => <Meter value={getValue()} min={0} max={35} unit="dB" />,
  }),
  col.accessor((s) => s.latest?.demodBps || undefined, {
    id: "payload",
    header: "Payload",
    sortUndefined: "last",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ row }) => (row.original.latest ? rate(row.original.latest.demodBps) : "—"),
  }),
  col.accessor((s) => (s.latest ? HEALTH_RANK[s.latest.health] : undefined), {
    id: "health",
    header: "Health",
    sortUndefined: "last",
    sortDescFirst: true,
    cell: ({ row }) =>
      row.original.latest ?
        <HealthBadge health={row.original.latest.health} />
      : <Text span size="sm" c="dimmed">
          not sampled
        </Text>,
  }),
  col.accessor((s) => (s.day.samples ? s.day.good / s.day.samples : undefined), {
    id: "decodes",
    header: "Clean decodes (24h)",
    sortUndefined: "last",
    sortDescFirst: true,
    cell: ({ row }) => <DecodeBar day={row.original.day} />,
  }),
  col.accessor((s) => s.day.snrDb?.min, {
    id: "snrRange",
    header: "SNR 24h min–max",
    sortUndefined: "last",
    sortDescFirst: true,
    cell: ({ row }) => {
      const r = row.original.day.snrDb;
      return (
        <Text span size="sm" style={{ whiteSpace: "nowrap" }}>
          {r ? `${num(r.min)}–${num(r.max)} dB` : "—"}
        </Text>
      );
    },
  }),
  col.accessor((s) => (s.latest ? new Date(s.latest.time).getTime() : undefined), {
    id: "lastSample",
    header: "Last sample",
    sortUndefined: "last",
    sortDescFirst: true,
    cell: ({ row }) => (
      <Text span size="sm" c="dimmed">
        {row.original.latest ? ago(row.original.latest.time) : "—"}
      </Text>
    ),
  }),
];

interface StationsTableProps {
  stations: Station[];
  selected: number | null;
  onSelect: (freqHz: number) => void;
  emptyMessage: string;
}

export default function StationsTable({ stations, selected, onSelect, emptyMessage }: StationsTableProps) {
  const [sorting, setSorting] = usePersistedSorting("stations", [{ id: "rf", desc: false }]);
  const table = useReactTable({
    data: stations,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getRowId: (s) => String(s.freqHz),
  });
  return (
    <DataTable
      table={table}
      minWidth={1100}
      emptyMessage={emptyMessage}
      rowProps={(row) => ({
        tabIndex: 0,
        style: { cursor: "pointer" },
        bg: row.original.freqHz === selected ? "var(--mantine-color-default-hover)" : undefined,
        "aria-selected": row.original.freqHz === selected,
        onClick: () => onSelect(row.original.freqHz),
        onKeyDown: (e) => {
          if (e.key === "Enter") onSelect(row.original.freqHz);
        },
      })}
    />
  );
}
