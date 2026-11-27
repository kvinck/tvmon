import {
  Alert,
  Button,
  Group,
  Modal,
  Paper,
  SegmentedControl,
  SimpleGrid,
  Stack,
  Table,
  Text,
  Title,
} from "@mantine/core";
import { useDisclosure } from "@mantine/hooks";
import { useNavigate, useSearchParams } from "react-router-dom";
import { PLPLockBadge, StandardBadge } from "@/components/Badges";
import HistoryChart from "@/components/HistoryChart";
import CaptureCard from "@/components/stations/CaptureCard";
import SignalingCard from "@/components/stations/SignalingCard";
import SignalMap from "@/components/stations/SignalMap";
import TransportCard from "@/components/stations/TransportCard";
import StatTile from "@/components/StatTile";
import { useForgetStation, useSignaling, useStartAim, useStationSamples, useTransport } from "@/hooks/api/useTvmon";
import { STANDARD_COLOR } from "@/theme";
import { L1Basic, Station, Summary } from "@/types/api";
import { ago, hexId, mhz, num } from "@/utils/format";

const RANGES = [
  { value: "6", label: "6h" },
  { value: "24", label: "24h" },
  { value: "168", label: "7d" },
  { value: "720", label: "30d" },
];

function useRangeHours(): [number, (hours: string) => void] {
  const [params, setParams] = useSearchParams();
  const value = params.get("range") ?? "24";
  const hours = RANGES.some((r) => r.value === value) ? Number(value) : 24;
  return [hours, (next) => setParams({ range: next }, { replace: true })];
}

function snrBracket(minLock: number | null, maxFail: number | null): string {
  if (maxFail !== null && minLock !== null) return `fails ≤ ${num(maxFail)} · decodes ≥ ${num(minLock)} dB`;
  if (minLock !== null) return `decodes ≥ ${num(minLock)} dB`;
  if (maxFail !== null) return `fails ≤ ${num(maxFail)} dB`;
  return "—";
}

function PLPCard({ station, summary }: { station: Station; summary: Summary }) {
  const latest = new Map((station.latest?.plps ?? []).map((p) => [p.id, p]));
  return (
    <Paper withBorder p="md">
      <Title order={4} mb="xs">
        Physical layer pipes
      </Title>
      <Table.ScrollContainer minWidth={900}>
        <Table verticalSpacing="xs">
          <Table.Thead>
            <Table.Tr>
              {["PLP", "Subframe", "Modulation", "Code rate", "Layer", "TI", "LLS", "Latest"].map((c) => (
                <Table.Th key={c}>{c}</Table.Th>
              ))}
              <Table.Th ta="right">Decoded</Table.Th>
              <Table.Th>Observed SNR threshold</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {summary.plps.length === 0 && (
              <Table.Tr>
                <Table.Td colSpan={10} c="dimmed">
                  No PLP data in this range.
                </Table.Td>
              </Table.Tr>
            )}
            {summary.plps.map((p) => {
              const cur = latest.get(p.id);
              let lls = "—";
              if (cur) lls = cur.lls ? "yes" : "no";
              return (
                <Table.Tr key={p.id}>
                  <Table.Td>{p.id}</Table.Td>
                  <Table.Td>{cur?.subframe ?? "—"}</Table.Td>
                  <Table.Td>{p.modulation.toUpperCase()}</Table.Td>
                  <Table.Td>{p.codeRate}</Table.Td>
                  <Table.Td>{cur?.layer ?? "—"}</Table.Td>
                  <Table.Td>{cur?.timeInterleaver.toUpperCase() ?? "—"}</Table.Td>
                  <Table.Td>{lls}</Table.Td>
                  <Table.Td>
                    <PLPLockBadge locked={cur?.locked ?? null} />
                  </Table.Td>
                  <Table.Td ta="right">{p.selected ? `${p.locked}/${p.selected}` : "—"}</Table.Td>
                  <Table.Td>{snrBracket(p.minLockSnrDb, p.maxFailSnrDb)}</Table.Td>
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      <Text size="xs" c="dimmed" mt="xs">
        The threshold bracket comes from your own samples: the highest SNR at which this PLP failed and the lowest at
        which it decoded.
      </Text>
    </Paper>
  );
}

function ServicesCard({ station }: { station: Station }) {
  const atsc3 = station.standard === "atsc3";
  return (
    <Paper withBorder p="md">
      <Title order={4} mb="xs">
        {atsc3 ? "Services (SLT)" : "Programs (PSIP)"}
      </Title>
      {station.services.length === 0 ?
        <Text c="dimmed" size="sm">
          No service table received yet.
        </Text>
      : <Table verticalSpacing="xs">
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Channel</Table.Th>
              <Table.Th>Name</Table.Th>
              <Table.Th>{atsc3 ? "Service ID" : "Program"}</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {station.services.map((s) => (
              <Table.Tr key={s.program}>
                <Table.Td>{s.vchannel}</Table.Td>
                <Table.Td>{s.name}</Table.Td>
                <Table.Td>{s.program}</Table.Td>
                <Table.Td c="dimmed">{s.encrypted ? "Encrypted (DRM)" : ""}</Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      }
    </Paper>
  );
}

function L1Card({ l1 }: { l1: L1Basic }) {
  const f = l1.firstSubframe;
  const rows: [string, string | number][] = [
    ["Subframes", l1.numSubframes],
    ["FFT size (first subframe)", f.fftSize],
    ["Guard interval", f.guardInterval],
    ["Scattered pilot pattern", f.pilotPattern],
    ["Pilot boost", f.pilotBoost],
    ["Data OFDM symbols", f.ofdmSymbols],
    ["Reduced carriers (Cred)", f.reducedCarriers],
    ["MISO / MIMO", `${f.miso} / ${f.mimo ? "yes" : "no"}`],
    ["Preamble symbols", l1.preambleSymbols],
    ["PAPR reduction", l1.paprReduction],
    ["Frame length mode", l1.frameLengthMode],
    ["Time info", l1.timeInfo],
    ["L1-Detail size", `${l1.l1DetailBytes} bytes`],
  ];
  return (
    <Paper withBorder p="md">
      <Title order={4} mb="xs">
        L1-Basic signaling
      </Title>
      <Table verticalSpacing={4}>
        <Table.Tbody>
          {rows.map(([k, v]) => (
            <Table.Tr key={k}>
              <Table.Td c="dimmed">{k}</Table.Td>
              <Table.Td>{v}</Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Paper>
  );
}

export default function StationDetail({ station }: { station: Station }) {
  const navigate = useNavigate();
  const [hours, setHours] = useRangeHours();
  const { data, error } = useStationSamples(station.freqHz, hours);
  const aim = useStartAim();
  const forget = useForgetStation();
  const atsc3 = station.standard === "atsc3";
  const { data: signaling = null } = useSignaling(station.freqHz, atsc3);
  const transport = useTransport(station.freqHz, !atsc3);
  const [confirming, confirm] = useDisclosure(false);

  const color = STANDARD_COLOR[station.standard];
  const now = Date.now();
  const domain: [number, number] = [now - hours * 3600e3, now];
  const samples = data?.samples ?? [];
  const sum = data?.summary;
  const pct = (n: number) => (sum?.samples ? `${Math.round((n / sum.samples) * 100)}%` : "—");

  return (
    <Stack gap="md">
      <Paper withBorder p="md">
        <Group justify="space-between">
          <Group gap="md">
            <Title order={3}>
              RF {station.rfChannel} · {mhz(station.freqHz)}
            </Title>
            <StandardBadge standard={station.standard} />
            <Text size="sm" c="dimmed">
              {station.standard === "atsc3" ? "BSID" : "TSID"} {hexId(station.tsid)} · first seen{" "}
              {ago(station.firstSeen)}
            </Text>
          </Group>
          <Group gap="sm">
            <SegmentedControl data={RANGES} value={String(hours)} onChange={setHours} />
            <Button
              variant="default"
              loading={aim.isPending}
              onClick={() => aim.mutate(station.freqHz, { onSuccess: () => void navigate("/aim") })}
            >
              Aim antenna
            </Button>
            <Button variant="default" color="red" onClick={confirm.open}>
              Forget
            </Button>
          </Group>
        </Group>
        {(aim.error ?? forget.error) && (
          <Alert color="red" mt="sm">
            {(aim.error ?? forget.error)?.message}
          </Alert>
        )}
      </Paper>

      <Modal opened={confirming} onClose={confirm.close} title={`Forget RF ${station.rfChannel}?`}>
        <Text size="sm">This deletes the transmitter and all of its sample history.</Text>
        <Group justify="flex-end" mt="md">
          <Button variant="default" onClick={confirm.close}>
            Cancel
          </Button>
          <Button
            color="red"
            loading={forget.isPending}
            onClick={() =>
              forget.mutate(station.freqHz, {
                onSuccess: () => {
                  confirm.close();
                  void navigate("/stations");
                },
              })
            }
          >
            Forget
          </Button>
        </Group>
      </Modal>

      {error && <Alert color="red">{error.message}</Alert>}

      <SimpleGrid cols={{ base: 2, md: 5 }} spacing="sm">
        <StatTile
          label="Clean decodes"
          value={pct(sum?.good ?? 0)}
          foot={`${sum?.good ?? 0} of ${sum?.samples ?? 0} samples`}
        />
        <StatTile label="Degraded" value={`${sum?.degraded ?? 0}`} foot="errors or partial PLP decode" />
        <StatTile label="Failed" value={`${sum?.failed ?? 0}`} foot="no lock or no PLP decoded" />
        <StatTile
          label="SNR avg"
          value={num(sum?.snrDb?.avg)}
          unit="dB"
          foot={sum?.snrDb ? `${num(sum.snrDb.min)} – ${num(sum.snrDb.max)} dB` : undefined}
        />
        <StatTile
          label="Signal avg"
          value={num(sum?.signalDbm?.avg, 0)}
          unit="dBm"
          foot={sum?.signalDbm ? `${num(sum.signalDbm.min, 0)} – ${num(sum.signalDbm.max, 0)} dBm` : undefined}
        />
      </SimpleGrid>

      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing="md">
        <Paper withBorder p="md">
          <Title order={4} mb="xs">
            SNR (dB)
          </Title>
          <HistoryChart
            name="SNR"
            unit="dB"
            color={color}
            domain={domain}
            points={samples.map((s) => ({
              t: new Date(s.time).getTime(),
              v: s.locked ? s.snrDb : null,
              health: s.health,
            }))}
          />
        </Paper>
        <Paper withBorder p="md">
          <Title order={4} mb="xs">
            Signal power (dBm)
          </Title>
          <HistoryChart
            name="Signal power"
            unit="dBm"
            color={color}
            domain={domain}
            digits={0}
            points={samples.map((s) => ({ t: new Date(s.time).getTime(), v: s.signalDbm, health: s.health }))}
          />
        </Paper>
      </SimpleGrid>

      {station.standard === "atsc3" && sum && <PLPCard station={station} summary={sum} />}

      {atsc3 && <SignalMap station={station} snapshot={signaling} />}

      {atsc3 && <SignalingCard freqHz={station.freqHz} snapshot={signaling} />}

      {atsc3 && <CaptureCard station={station} />}

      {!atsc3 && (
        <TransportCard
          station={station}
          snapshot={transport.data ?? null}
          loadError={transport.error}
          loading={transport.isPending}
        />
      )}

      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing="md">
        {!signaling?.services.length && !transport.data && <ServicesCard station={station} />}
        {station.l1 && <L1Card l1={station.l1} />}
      </SimpleGrid>
    </Stack>
  );
}
