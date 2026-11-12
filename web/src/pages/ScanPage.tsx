import { Alert, Button, Group, Paper, Progress, Stack, Text, Title } from "@mantine/core";
import { createColumnHelper, getCoreRowModel, getSortedRowModel, useReactTable } from "@tanstack/react-table";
import { StandardBadge } from "@/components/Badges";
import BandChart from "@/components/BandChart";
import DataTable from "@/components/DataTable";
import { useRequestScan, useScan, useStatus } from "@/hooks/api/useTvmon";
import { usePersistedSorting } from "@/hooks/usePersistedSorting";
import { ScanPoint } from "@/types/api";
import { clock, mhz } from "@/utils/format";

const col = createColumnHelper<ScanPoint>();

const columns = [
  col.accessor("rfChannel", { header: "RF" }),
  col.accessor("freqHz", { header: "Frequency", cell: ({ getValue }) => mhz(getValue()) }),
  col.accessor("standard", { header: "Standard", cell: ({ getValue }) => <StandardBadge standard={getValue()} /> }),
  col.accessor("signalDbm", {
    header: "Signal",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ getValue }) => `${getValue().toFixed(0)} dBm`,
  }),
  col.accessor("snrDb", {
    header: "SNR",
    sortDescFirst: true,
    meta: { numeric: true },
    cell: ({ getValue }) => `${getValue().toFixed(1)} dB`,
  }),
];

function LockedChannels({ points }: { points: ScanPoint[] }) {
  const [sorting, setSorting] = usePersistedSorting("scan", [{ id: "rfChannel", desc: false }]);
  const table = useReactTable({
    data: points,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getRowId: (p) => String(p.rfChannel),
  });
  return <DataTable table={table} minWidth={600} emptyMessage="Nothing has locked yet." />;
}

export default function ScanPage() {
  const scan = useScan();
  const status = useStatus();
  const request = useRequestScan();
  const progress = status.data?.scan ?? null;
  const points = scan.data?.points ?? [];

  let summary = "No scan yet.";
  if (scan.data) {
    const started = clock(new Date(scan.data.started).getTime(), true);
    summary = `Last scan ${started}${scan.data.finished || progress ? "" : " (incomplete)"}`;
    if (progress) summary = `Scan started ${started}`;
  }

  return (
    <Stack gap="md">
      <Paper withBorder p="md">
        <Group justify="space-between">
          <div>
            <Title order={3}>Band scan</Title>
            <Text size="sm" c="dimmed">
              {summary}
            </Text>
          </div>
          <Button loading={request.isPending} disabled={progress !== null} onClick={() => request.mutate()}>
            Run band scan
          </Button>
        </Group>
        {progress && (
          <Stack gap={6} mt="md">
            <Text size="sm" c="dimmed">
              {progress.done} of {progress.total} channels done
              {progress.probing.length > 0 && ` · probing RF ${progress.probing.join(", ")}`}…
            </Text>
            <Progress value={(progress.done / progress.total) * 100} animated aria-label="Scan progress" />
          </Stack>
        )}
        {(request.error ?? scan.error) && (
          <Alert color="red" mt="sm">
            {(request.error ?? scan.error)?.message}
          </Alert>
        )}
      </Paper>
      {points.length > 0 && (
        <>
          <Paper withBorder p="md">
            <Title order={4} mb="xs">
              Signal power by RF channel
            </Title>
            <BandChart points={points} scanning={progress?.probing ?? []} />
          </Paper>
          <Paper withBorder>
            <LockedChannels points={points.filter((p) => p.standard !== null)} />
          </Paper>
        </>
      )}
    </Stack>
  );
}
