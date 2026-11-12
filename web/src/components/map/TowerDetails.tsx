import { Anchor, Divider, Group, Stack, Text } from "@mantine/core";
import { Link } from "react-router-dom";
import { HealthBadge, StandardBadge } from "@/components/Badges";
import { bearingText, Tower } from "@/utils/geo";

const SERVICE_LABEL = { DTV: "full power", DCA: "Class A", LPD: "low power", LPT: "translator" } as const;

/** The stations at a tower with what tvmon last received from each. */
export default function TowerDetails({ tower }: { tower: Tower }) {
  return (
    <Stack gap={6} miw={220}>
      {tower.entries.map(({ station, site }, i) => (
        <Stack key={`${station.freqHz}-${site.facilityId}`} gap={2}>
          {i > 0 && <Divider my={4} />}
          <Group gap={6} justify="space-between" wrap="nowrap">
            <Anchor component={Link} to={`/stations/${station.freqHz}`} fw={600} size="sm">
              {site.callsign}
            </Anchor>
            <Text size="xs" c="dimmed">
              RF {station.rfChannel}
            </Text>
          </Group>
          <Text size="xs" c="dimmed">
            {site.city}, {site.state} · {SERVICE_LABEL[site.service]}
            {site.erpKw !== null && ` · ${site.erpKw} kW ERP`}
            {site.haatM !== null && ` · ${Math.round(site.haatM)} m HAAT`}
          </Text>
          {site.distanceKm !== null && site.bearingDeg !== null && (
            <Text size="xs" c="dimmed">
              {site.distanceKm.toFixed(1)} km away at {bearingText(site.bearingDeg)}
            </Text>
          )}
          <Group gap="sm">
            <StandardBadge standard={station.standard} />
            {station.latest ?
              <>
                <HealthBadge health={station.latest.health} />
                <Text span size="sm">
                  {station.latest.signalDbm.toFixed(0)} dBm
                  {station.latest.locked && ` · SNR ${station.latest.snrDb.toFixed(1)} dB`}
                </Text>
              </>
            : <Text span size="sm" c="dimmed">
                no sample in 24h
              </Text>
            }
          </Group>
        </Stack>
      ))}
    </Stack>
  );
}
