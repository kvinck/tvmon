import { Alert, Badge, Button, Group, Paper, Select, SimpleGrid, Stack, Text, Title } from "@mantine/core";
import { useState } from "react";
import { PLPLockBadge, StandardBadge } from "@/components/Badges";
import HistoryChart from "@/components/HistoryChart";
import StatTile from "@/components/StatTile";
import { useAim, useStartAim, useStations, useStopAim } from "@/hooks/api/useTvmon";
import { STANDARD_COLOR } from "@/theme";
import { AimState, Station } from "@/types/api";
import { mhz, STANDARD_LABEL } from "@/utils/format";

const WINDOW_MS = 10 * 60e3;

function stationLabel(s: Station): string {
  const name = s.services[0] ? ` · ${s.services[0].name}` : "";
  return `RF ${s.rfChannel} · ${mhz(s.freqHz)} · ${STANDARD_LABEL[s.standard]}${name}`;
}

function AimPicker({ stations }: { stations: Station[] }) {
  const [freqHz, setFreqHz] = useState<string | null>(null);
  const start = useStartAim();
  return (
    <Paper withBorder p="md">
      <Title order={3}>Antenna aiming</Title>
      <Text size="sm" c="dimmed" mb="md">
        Dedicates one tuner to a transmitter and reads signal, SNR and decode status every second. The tuner is released
        when you stop or after two minutes without this page open.
      </Text>
      {stations.length === 0 ?
        <Text c="dimmed">Run a band scan first.</Text>
      : <Group align="flex-end">
          <Select
            label="Transmitter"
            placeholder="Choose a transmitter"
            data={stations.map((s) => ({ value: String(s.freqHz), label: stationLabel(s) }))}
            value={freqHz}
            onChange={setFreqHz}
            w={420}
            searchable
          />
          <Button disabled={freqHz === null} loading={start.isPending} onClick={() => start.mutate(Number(freqHz))}>
            Start
          </Button>
        </Group>
      }
      {start.error && (
        <Alert color="red" mt="sm">
          Could not start: {start.error.message}
        </Alert>
      )}
    </Paper>
  );
}

function AimSession({ aim }: { aim: AimState }) {
  const stop = useStopAim();
  const readings = aim.readings.map((r) => ({ ...r, t: new Date(r.time).getTime() }));
  const last = readings.at(-1);
  const st = last?.status;
  const locked = st !== undefined && st.lock !== "none";
  const lockedSnrs = readings.filter((r) => r.status.lock !== "none").map((r) => r.status.snrDb);
  const peakSnr = lockedSnrs.length ? Math.max(...lockedSnrs) : null;
  const peakSignal = readings.length ? Math.max(...readings.map((r) => r.status.signalDbm)) : null;
  const color = STANDARD_COLOR[aim.standard];
  const now = Date.now();
  const domain: [number, number] = [now - WINDOW_MS, now];

  let lockText = "—";
  if (st) lockText = locked ? st.lock.toUpperCase() : "None";

  return (
    <Stack gap="md">
      <Paper withBorder p="md">
        <Group justify="space-between">
          <Group gap="md">
            <Title order={3}>
              Aiming: RF {aim.rfChannel} · {mhz(aim.freqHz)}
            </Title>
            <StandardBadge standard={aim.standard} />
            <Text size="sm" c="dimmed">
              tuner {aim.tuner} · {readings.length} readings
            </Text>
          </Group>
          <Button variant="default" loading={stop.isPending} onClick={() => stop.mutate()}>
            Stop
          </Button>
        </Group>
        {stop.error && (
          <Alert color="red" mt="sm">
            {stop.error.message}
          </Alert>
        )}
      </Paper>
      <SimpleGrid cols={{ base: 2, md: 4 }} spacing="sm">
        <StatTile
          label="SNR"
          value={locked ? st.snrDb.toFixed(1) : "—"}
          unit="dB"
          foot={peakSnr !== null ? `peak ${peakSnr.toFixed(1)} dB` : undefined}
        />
        <StatTile
          label="Signal"
          value={st ? `${st.signalDbm}` : "—"}
          unit="dBm"
          foot={peakSignal !== null ? `peak ${peakSignal} dBm` : undefined}
        />
        <StatTile
          label="Symbol quality"
          value={st ? `${st.seqPct}` : "—"}
          unit="%"
          foot="SEQ: 100 = no uncorrected errors"
        />
        <StatTile label="Demod lock" value={lockText} foot={st ? `SNQ ${st.snqPct}%` : undefined} />
      </SimpleGrid>
      {aim.standard === "atsc3" && last && last.plps.length > 0 && (
        <Paper withBorder p="md">
          <Title order={4} mb="xs">
            PLP decode
          </Title>
          <Group gap="sm">
            {last.plps.map((p) => (
              <Badge key={p.id} variant="default" size="lg" tt="none" fw={500}>
                <Group gap={6} wrap="nowrap">
                  PLP {p.id} · {p.modulation.toUpperCase()} {p.codeRate}
                  <PLPLockBadge locked={p.locked} />
                </Group>
              </Badge>
            ))}
          </Group>
        </Paper>
      )}
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing="md">
        <Paper withBorder p="md">
          <Title order={4} mb="xs">
            SNR, last 10 minutes (dB)
          </Title>
          <HistoryChart
            name="SNR"
            unit="dB"
            color={color}
            domain={domain}
            points={readings.map((r) => ({ t: r.t, v: r.status.lock !== "none" ? r.status.snrDb : null }))}
          />
        </Paper>
        <Paper withBorder p="md">
          <Title order={4} mb="xs">
            Signal power, last 10 minutes (dBm)
          </Title>
          <HistoryChart
            name="Signal power"
            unit="dBm"
            color={color}
            domain={domain}
            digits={0}
            points={readings.map((r) => ({ t: r.t, v: r.status.signalDbm }))}
          />
        </Paper>
      </SimpleGrid>
    </Stack>
  );
}

export default function AimPage() {
  const aim = useAim();
  const stations = useStations();
  if (aim.error) return <Alert color="red">{aim.error.message}</Alert>;
  if (aim.isPending) return null;
  if (aim.data) return <AimSession aim={aim.data} />;
  return <AimPicker stations={stations.data ?? []} />;
}
