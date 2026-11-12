import { Alert, Button, Paper, Text } from "@mantine/core";
import { createColumnHelper, getCoreRowModel, getSortedRowModel, useReactTable } from "@tanstack/react-table";
import { Link } from "react-router-dom";
import { StandardBadge } from "@/components/Badges";
import DataTable from "@/components/DataTable";
import { useLineup } from "@/hooks/api/useTvmon";
import { usePersistedSorting } from "@/hooks/usePersistedSorting";
import { LineupEntry } from "@/types/api";
import { mhz, vchannelKey } from "@/utils/format";

const col = createColumnHelper<LineupEntry>();

const yes = (v: number) => (v ? "yes" : "");

const columns = [
  col.accessor((e) => vchannelKey(e.GuideNumber), {
    id: "channel",
    header: "Channel",
    cell: ({ row }) => <strong>{row.original.GuideNumber}</strong>,
  }),
  col.accessor("GuideName", { header: "Name" }),
  col.accessor((e) => e.VideoCodec || undefined, {
    id: "video",
    header: "Video",
    sortUndefined: "last",
    cell: ({ getValue }) => getValue() ?? "—",
  }),
  col.accessor((e) => e.AudioCodec || undefined, {
    id: "audio",
    header: "Audio",
    sortUndefined: "last",
    cell: ({ getValue }) => getValue() ?? "—",
  }),
  col.accessor("HD", { header: "HD", sortDescFirst: true, cell: ({ getValue }) => yes(getValue()) }),
  col.accessor("DRM", { header: "DRM", sortDescFirst: true, cell: ({ getValue }) => yes(getValue()) }),
  col.accessor("SignalQuality", {
    header: "Device signal / quality",
    sortDescFirst: true,
    cell: ({ row }) => `${row.original.SignalStrength}% / ${row.original.SignalQuality}%`,
  }),
  col.accessor((e) => e.rfChannel ?? undefined, {
    id: "transmitter",
    header: "Transmitter",
    sortUndefined: "last",
    cell: ({ row }) => {
      const e = row.original;
      if (e.rfChannel === null || e.freqHz === null) {
        return (
          <Text span size="sm" c="dimmed">
            not in any received service table
          </Text>
        );
      }
      return (
        <span>
          <StandardBadge standard={e.standard} /> RF {e.rfChannel} · {mhz(e.freqHz)}
        </span>
      );
    },
  }),
  col.display({
    id: "watch",
    header: "",
    cell: ({ row }) => {
      const e = row.original;
      // The server can only tune channels on a scanned transmitter, and the device refuses DRM ones.
      if (e.freqHz === null || e.DRM) return null;
      return (
        <Button component={Link} to={`/watch/${e.GuideNumber}`} size="compact-xs" variant="light">
          Watch
        </Button>
      );
    },
  }),
];

export default function LineupPage() {
  const lineup = useLineup();
  const [sorting, setSorting] = usePersistedSorting("lineup", [{ id: "channel", desc: false }]);
  const table = useReactTable({
    data: lineup.data ?? [],
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getRowId: (e) => e.GuideNumber,
  });
  if (lineup.error) return <Alert color="red">{lineup.error.message}</Alert>;
  return (
    <Paper withBorder>
      <DataTable table={table} minWidth={900} emptyMessage={lineup.isPending ? "Loading…" : "The lineup is empty."} />
    </Paper>
  );
}
