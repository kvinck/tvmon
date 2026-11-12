import { Alert, Paper, Stack } from "@mantine/core";
import { useEffect, useRef } from "react";
import { useNavigate, useParams } from "react-router-dom";
import StationDetail from "@/components/stations/StationDetail";
import StationsTable from "@/components/stations/StationsTable";
import { useStations, useStatus } from "@/hooks/api/useTvmon";

export default function StationsPage() {
  const navigate = useNavigate();
  const params = useParams();
  const selected = params.freqHz ? Number(params.freqHz) : null;
  const stations = useStations();
  const status = useStatus();
  const detailRef = useRef<HTMLDivElement>(null);
  const station = stations.data?.find((s) => s.freqHz === selected);

  useEffect(() => {
    if (selected !== null) detailRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  }, [selected]);

  if (stations.error) return <Alert color="red">{stations.error.message}</Alert>;

  return (
    <Stack gap="md">
      <Paper withBorder>
        <StationsTable
          stations={stations.data ?? []}
          selected={selected}
          onSelect={(freqHz) => void navigate(freqHz === selected ? "/stations" : `/stations/${freqHz}`)}
          emptyMessage={
            status.data?.scan ?
              "Band scan in progress — transmitters will appear here."
            : "No transmitters yet. Run a band scan."
          }
        />
      </Paper>
      <div ref={detailRef}>{station && <StationDetail key={station.freqHz} station={station} />}</div>
    </Stack>
  );
}
