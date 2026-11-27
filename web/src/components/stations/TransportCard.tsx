import {
  Accordion,
  Alert,
  Button,
  Group,
  Paper,
  Progress,
  ScrollArea,
  SimpleGrid,
  Stack,
  Table,
  Text,
  Title,
} from "@mantine/core";
import { IconRefresh } from "@tabler/icons-react";
import StatTile from "@/components/StatTile";
import { useRefreshTransport } from "@/hooks/api/useTvmon";
import { Station, TransportSnapshot, TransportStream } from "@/types/api";
import { ago, bitrate, hexId, num } from "@/utils/format";

function measuredRate(snapshot: TransportSnapshot, packets: number): string {
  return snapshot.bitrate ? bitrate((packets / snapshot.packets) * snapshot.bitrate) : "—";
}

function streamFormat(stream: TransportStream): string {
  const info = [];
  if (stream.video) {
    const { width, height, progressive, frameRate, aspectRatio, chroma } = stream.video;
    let scan = "";
    if (progressive !== undefined) scan = progressive ? "p" : "i";
    info.push(`${width} × ${height}${scan}`);
    if (frameRate) info.push(`${num(frameRate, 2)} fps`);
    if (aspectRatio) info.push(aspectRatio);
    if (chroma) info.push(chroma);
  }
  if (stream.audio) {
    info.push(stream.audio.channelLayout, `${stream.audio.sampleRate / 1000} kHz`);
  }
  if (stream.languages?.length) info.push(stream.languages.join(", "));
  return info.join(" · ") || "—";
}

function ProgramList({ station, snapshot }: { station: Station; snapshot: TransportSnapshot }) {
  const services = new Map(station.services.map((service) => [service.program, service]));
  const pids = new Map(snapshot.pids.map((pid) => [pid.id, pid.packets]));
  return (
    <Stack gap="sm">
      {snapshot.programs.map((program) => {
        const service = services.get(program.number);
        const channel = program.channel || service?.vchannel;
        const name = program.name || service?.name;
        const title = [channel, name].filter(Boolean).join(" ");
        const share = (100 * program.packets) / snapshot.packets;
        return (
          <Paper key={program.number} withBorder p="sm">
            <Group justify="space-between" align="start" gap="xs">
              <div>
                <Title order={5}>{title || `Program ${program.number}`}</Title>
                <Text size="xs" c="dimmed">
                  {title && `Program ${program.number} · `}
                  PMT {hexId(program.pmtPid)} · PCR {hexId(program.pcrPid ?? null)}
                  {program.sourceId !== undefined && ` · Source ID ${program.sourceId}`}
                </Text>
              </div>
              <Text size="sm" fw={500}>
                {measuredRate(snapshot, program.packets)} · {num(share, 2)}%
              </Text>
            </Group>
            <Progress
              aria-label={`Share of multiplex for ${title || `program ${program.number}`}`}
              value={share}
              size="xs"
              mt="xs"
            />
            {program.streams.length === 0 ?
              <Text size="sm" c="dimmed" mt="xs">
                No elementary streams decoded in the sample.
              </Text>
            : <Table.ScrollContainer minWidth={610} mt="xs">
                <Table verticalSpacing="xs">
                  <Table.Thead>
                    <Table.Tr>
                      <Table.Th>PID</Table.Th>
                      <Table.Th>Stream</Table.Th>
                      <Table.Th>Format</Table.Th>
                      <Table.Th ta="right">Measured</Table.Th>
                      <Table.Th ta="right">Codec header</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody>
                    {program.streams.map((stream) => {
                      const headerBps = stream.video?.headerBps ?? stream.audio?.headerBps;
                      return (
                        <Table.Tr key={stream.pid}>
                          <Table.Td ff="monospace">{hexId(stream.pid)}</Table.Td>
                          <Table.Td>
                            {stream.codec}
                            {stream.captions?.map((caption) => (
                              <Text
                                key={`${caption.digital}-${caption.number}-${caption.language}`}
                                size="xs"
                                c="dimmed"
                              >
                                {caption.digital ? "CEA-708 service" : "CEA-608 field"} {caption.number}
                                {caption.language && ` · ${caption.language}`}
                              </Text>
                            ))}
                          </Table.Td>
                          <Table.Td>{streamFormat(stream)}</Table.Td>
                          <Table.Td ta="right">{measuredRate(snapshot, pids.get(stream.pid) ?? 0)}</Table.Td>
                          <Table.Td ta="right">{headerBps ? bitrate(headerBps) : "—"}</Table.Td>
                        </Table.Tr>
                      );
                    })}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
            }
          </Paper>
        );
      })}
    </Stack>
  );
}

function PacketDetails({ snapshot }: { snapshot: TransportSnapshot }) {
  return (
    <Accordion variant="contained">
      <Accordion.Item value="pids">
        <Accordion.Control>PID usage ({snapshot.pids.length})</Accordion.Control>
        <Accordion.Panel>
          <ScrollArea.Autosize mah={440} type="auto">
            <Table.ScrollContainer minWidth={420}>
              <Table verticalSpacing="xs">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>PID</Table.Th>
                    <Table.Th>Use</Table.Th>
                    <Table.Th ta="right">Packets</Table.Th>
                    <Table.Th ta="right">Share</Table.Th>
                    <Table.Th ta="right">Measured</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {snapshot.pids.map((pid) => (
                    <Table.Tr key={pid.id}>
                      <Table.Td ff="monospace">{hexId(pid.id)}</Table.Td>
                      <Table.Td>{pid.label || "—"}</Table.Td>
                      <Table.Td ta="right">{pid.packets.toLocaleString()}</Table.Td>
                      <Table.Td ta="right">{num((100 * pid.packets) / snapshot.packets, 2)}%</Table.Td>
                      <Table.Td ta="right">{measuredRate(snapshot, pid.packets)}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </ScrollArea.Autosize>
        </Accordion.Panel>
      </Accordion.Item>
      <Accordion.Item value="tables">
        <Accordion.Control>Signaling tables</Accordion.Control>
        <Accordion.Panel>
          <Table verticalSpacing="xs">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Table</Table.Th>
                <Table.Th ta="right">Valid sections</Table.Th>
                <Table.Th ta="right">CRC failures</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {snapshot.tables.map((table) => (
                <Table.Tr key={table.id}>
                  <Table.Td>{table.name}</Table.Td>
                  <Table.Td ta="right">{table.sections.toLocaleString()}</Table.Td>
                  <Table.Td ta="right">{table.crcFailures.toLocaleString()}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Accordion.Panel>
      </Accordion.Item>
    </Accordion>
  );
}

interface TransportCardProps {
  station: Station;
  snapshot: TransportSnapshot | null;
  loadError: Error | null;
  loading: boolean;
}

export default function TransportCard({ station, snapshot, loadError, loading }: TransportCardProps) {
  const capture = useRefreshTransport(station.freqHz);
  const error = capture.error ?? loadError;
  return (
    <Paper withBorder p="md">
      <Stack gap="sm">
        <Group justify="space-between">
          <div>
            <Title order={4}>Transport stream</Title>
            <Text size="sm" c="dimmed">
              {snapshot && (
                <time dateTime={snapshot.captured} title={new Date(snapshot.captured).toLocaleString()}>
                  Captured {ago(snapshot.captured)}
                </time>
              )}
              {snapshot ? " · Refreshes during surveys" : "Captured automatically during surveys"}
            </Text>
          </div>
          <Button
            variant="default"
            leftSection={<IconRefresh size={16} />}
            loading={capture.isPending}
            onClick={() => capture.mutate()}
          >
            Capture now
          </Button>
        </Group>
        {error && <Alert color="red">{error.message}</Alert>}
        {snapshot ?
          <>
            <SimpleGrid cols={{ base: 2, lg: 4 }} spacing="xs">
              <StatTile
                label="Multiplex bitrate"
                value={snapshot.bitrate ? bitrate(snapshot.bitrate) : "—"}
                foot={`TSID ${hexId(snapshot.tsid)} · PAT v${snapshot.patVersion}`}
              />
              <StatTile label="Continuity errors" value={snapshot.continuityErrors.toLocaleString()} />
              <StatTile label="Transport errors (TEI)" value={snapshot.transportErrors.toLocaleString()} />
              <StatTile label="Table CRC failures" value={snapshot.crcFailures.toLocaleString()} />
            </SimpleGrid>
            <ProgramList station={station} snapshot={snapshot} />
            <PacketDetails snapshot={snapshot} />
            <Text size="xs" c="dimmed">
              Measured rates include transport packet overhead. Program shares include their PMT and any shared PIDs.
            </Text>
          </>
        : !error && (
            <Text size="sm" c="dimmed">
              {loading ? "Loading the latest capture…" : "No capture yet."}
            </Text>
          )
        }
      </Stack>
    </Paper>
  );
}
