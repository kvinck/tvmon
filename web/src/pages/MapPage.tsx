import { Alert, Button, Divider, Group, Paper, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { useState } from "react";
import PolarPlot from "@/components/map/PolarPlot";
import StreetMap from "@/components/map/StreetMap";
import TransmitterSitesTable, { SiteRow } from "@/components/map/TransmitterSitesTable";
import { useDownloadFCC, useSetReceiver, useStations, useTransmitterMap } from "@/hooks/api/useTvmon";
import { FCCExport, GeoPoint } from "@/types/api";
import { ago } from "@/utils/format";
import { mainSite, towers } from "@/utils/geo";

function exportText(fcc: FCCExport | null): string {
  if (!fcc) {
    return "Not downloaded yet. tvmon matches each transmitter to its licensed site in the FCC's public LMS database, a download of about 66 MB.";
  }
  // The export is dated by day; formatting in UTC keeps that day.
  const dated = new Date(fcc.dated).toLocaleDateString([], {
    timeZone: "UTC",
    month: "short",
    day: "numeric",
    year: "numeric",
  });
  return `LMS export of ${dated} · ${fcc.sites.toLocaleString()} licensed TV sites · downloaded ${ago(fcc.downloaded)}`;
}

const coordinates = (p: GeoPoint) => `${p.lat.toFixed(5)}°, ${p.lon.toFixed(5)}°`;

export default function MapPage() {
  const map = useTransmitterMap();
  const stations = useStations();
  const download = useDownloadFCC();
  const setReceiver = useSetReceiver();
  const [picking, setPicking] = useState(false);

  const error = map.error ?? stations.error;
  if (error) return <Alert color="red">{error.message}</Alert>;
  if (!map.data || !stations.data) return null;

  const { receiver, fcc, transmitters } = map.data;
  const byFreq = new Map(stations.data.map((s) => [s.freqHz, s]));
  const rows: SiteRow[] = transmitters.flatMap((tx) => {
    const station = byFreq.get(tx.freqHz);
    return station ? [{ station, site: mainSite(tx.sites), siteCount: tx.sites.length }] : [];
  });
  const placed = towers(transmitters, stations.data);
  const mutationError = download.error ?? setReceiver.error;

  const pick = (point: GeoPoint) => {
    setPicking(false);
    setReceiver.mutate(point);
  };

  let locationText = "Your antenna's location is not set.";
  if (picking) {
    locationText = "Click the map where your antenna is.";
  } else if (receiver) {
    locationText = `Your antenna: ${coordinates(receiver)}`;
  }

  return (
    <Stack gap="md">
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="nowrap" align="flex-start">
            <div>
              <Text fw={600}>FCC transmitter data</Text>
              <Text size="sm" c="dimmed">
                {exportText(fcc)}
              </Text>
            </div>
            <Button
              variant={fcc ? "default" : "filled"}
              loading={download.isPending}
              onClick={() => download.mutate()}
              style={{ flexShrink: 0 }}
            >
              {fcc ? "Update" : "Download"}
            </Button>
          </Group>
          <Divider />
          <Group justify="space-between" wrap="nowrap">
            <Text size="sm">{locationText}</Text>
            <Button
              variant="default"
              loading={setReceiver.isPending}
              onClick={() => setPicking(!picking)}
              style={{ flexShrink: 0 }}
            >
              {picking ? "Cancel" : "Set on map"}
            </Button>
          </Group>
        </Stack>
      </Paper>
      {mutationError && (
        <Alert
          color="red"
          withCloseButton
          onClose={() => {
            download.reset();
            setReceiver.reset();
          }}
        >
          {mutationError.message}
        </Alert>
      )}
      {fcc && !receiver && (
        <Alert color="blue">
          Set your antenna&apos;s location to see each transmitter&apos;s distance and bearing, and to identify channels
          that several stations share.
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, lg: 2 }}>
        <Paper withBorder style={{ overflow: "hidden" }}>
          <StreetMap receiver={receiver} towers={placed} onPick={picking ? pick : null} />
        </Paper>
        <Paper withBorder p="md">
          <Title order={5}>Bearing and distance</Title>
          {receiver ?
            <PolarPlot towers={placed} />
          : <Text size="sm" c="dimmed" mt="xs">
              Set your antenna&apos;s location to plot where each transmitter is.
            </Text>
          }
        </Paper>
      </SimpleGrid>
      <Paper withBorder>
        <TransmitterSitesTable rows={rows} />
      </Paper>
    </Stack>
  );
}
