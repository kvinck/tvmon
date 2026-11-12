import { BarChart } from "@mantine/charts";
import { Alert, Badge, Button, Group, Paper, SimpleGrid, Stack, Table, Text, Title } from "@mantine/core";
import { IconRefresh } from "@tabler/icons-react";
import { HealthBadge } from "@/components/Badges";
import StatTile from "@/components/StatTile";
import { bitrateRows, utcOffset } from "@/components/stations/signaling";
import { useRefreshSignaling } from "@/hooks/api/useTvmon";
import { STANDARD_COLOR } from "@/theme";
import { Health, Signaling, SignalingService, SigningCertificate } from "@/types/api";
import { ago, bitrate, hexId } from "@/utils/format";

const EXPIRY_WARNING_DAYS = 90;

function certificateHealth(cert: SigningCertificate, now: number): [Health, string] {
  const days = Math.floor((new Date(cert.notAfter).getTime() - now) / 86400e3);
  const date = new Date(cert.notAfter).toLocaleDateString();
  if (days < 0) return ["failed", `Expired ${date}`];
  if (days < EXPIRY_WARNING_DAYS) return ["degraded", `Expires ${date}`];
  return ["good", `Valid until ${date}`];
}

function plpLabel(snapshot: Signaling, group: number): string {
  const plps = snapshot.groups[group]?.plps ?? [];
  return plps.length > 0 ? plps.join(" + ") : "default";
}

function ServiceFlags({ service }: { service: SignalingService }) {
  return (
    <Group gap={4} wrap="nowrap">
      {service.protected && <Badge variant="light">DRM</Badge>}
      {service.hidden && (
        <Badge variant="light" color="gray">
          Hidden
        </Badge>
      )}
      {service.broadbandRequired && (
        <Badge variant="light" color="gray">
          Needs internet
        </Badge>
      )}
    </Group>
  );
}

function ServicesTable({ snapshot }: { snapshot: Signaling }) {
  const services = snapshot.services.toSorted((a, b) => a.major - b.major || a.minor - b.minor);
  return (
    <Table.ScrollContainer minWidth={760}>
      <Table verticalSpacing="xs">
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Channel</Table.Th>
            <Table.Th>Name</Table.Th>
            <Table.Th>Service ID</Table.Th>
            <Table.Th>Category</Table.Th>
            <Table.Th>Delivery</Table.Th>
            <Table.Th />
            <Table.Th>PLPs</Table.Th>
            <Table.Th ta="right">Bitrate</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {services.map((s) => (
            <Table.Tr key={s.id}>
              <Table.Td>
                {s.major}.{s.minor}
              </Table.Td>
              <Table.Td>{s.shortName}</Table.Td>
              <Table.Td>{s.id}</Table.Td>
              <Table.Td>{s.category}</Table.Td>
              <Table.Td>{s.protocol || "Broadband"}</Table.Td>
              <Table.Td>
                <ServiceFlags service={s} />
              </Table.Td>
              <Table.Td>{s.groups.map((g) => plpLabel(snapshot, g)).join(", ") || "—"}</Table.Td>
              <Table.Td ta="right">{s.bps > 0 ? bitrate(s.bps) : "—"}</Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

function BitrateChart({ snapshot }: { snapshot: Signaling }) {
  const rows = bitrateRows(snapshot);
  if (rows.length === 0) {
    return (
      <Text c="dimmed" size="sm">
        No traffic captured.
      </Text>
    );
  }
  return (
    <BarChart
      h={rows.length * 30 + 40}
      data={rows.map((r) => ({ name: r.name, mbps: r.bps / 1e6 }))}
      dataKey="name"
      orientation="vertical"
      series={[{ name: "mbps", label: "Bitrate", color: STANDARD_COLOR.atsc3 }]}
      valueFormatter={(mbps) => bitrate(mbps * 1e6)}
      gridAxis="x"
      xAxisProps={{ tickFormatter: String, tick: { fontSize: 12, fill: "var(--mantine-color-dimmed)" } }}
      xAxisLabel="Mb/s"
      yAxisProps={{ width: 150, interval: 0, tick: { fontSize: 12, fill: "var(--mantine-color-dimmed)" } }}
      barProps={{ radius: [0, 4, 4, 0], isAnimationActive: false }}
    />
  );
}

function CertificatesTable({ certificates }: { certificates: SigningCertificate[] }) {
  const now = Date.now();
  return (
    <Table verticalSpacing="xs">
      <Table.Thead>
        <Table.Tr>
          <Table.Th>Subject</Table.Th>
          <Table.Th>Organization</Table.Th>
          <Table.Th>Issuer</Table.Th>
          <Table.Th>Validity</Table.Th>
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {certificates.map((c) => {
          const [health, label] = certificateHealth(c, now);
          return (
            <Table.Tr key={`${c.subject}-${c.notAfter}`}>
              <Table.Td>{c.subject}</Table.Td>
              <Table.Td>{c.organization || "—"}</Table.Td>
              <Table.Td>{c.issuer}</Table.Td>
              <Table.Td>
                <HealthBadge health={health} label={label} />
              </Table.Td>
            </Table.Tr>
          );
        })}
      </Table.Tbody>
    </Table>
  );
}

function SnapshotView({ snapshot }: { snapshot: Signaling }) {
  const total = snapshot.groups.reduce((sum, g) => sum + g.bps, 0);
  const failed = snapshot.groups.filter((g) => g.error);
  const tables = snapshot.tables.map((t) => `${t.name} v${t.version}${t.signed ? " (signed)" : ""}`).join(", ");
  return (
    <Stack gap="md">
      {failed.map((g) => (
        <Alert key={g.plps.join(",")} color="yellow" variant="light">
          PLP {g.plps.join(" + ") || "default"}: {g.error}
        </Alert>
      ))}
      {snapshot.errors.map((e) => (
        <Alert key={e} color="yellow" variant="light">
          {e}
        </Alert>
      ))}
      <SimpleGrid cols={{ base: 2, md: 4 }} spacing="md">
        <StatTile label="BSID" value={hexId(snapshot.bsid)} />
        <StatTile label="Captured traffic" value={total > 0 ? bitrate(total) : "—"} />
        <StatTile label="Services" value={String(snapshot.services.length)} />
        <StatTile
          label="Time zone"
          value={snapshot.systemTime ? utcOffset(snapshot.systemTime.localOffset) : "—"}
          foot={snapshot.systemTime ? `${snapshot.systemTime.leapSeconds} leap seconds` : undefined}
        />
      </SimpleGrid>
      <Text size="sm" c="dimmed">
        LLS tables: {tables || "none received"}
      </Text>

      <Title order={5}>Services (SLT)</Title>
      {snapshot.services.length === 0 ?
        <Text c="dimmed" size="sm">
          No service list received.
        </Text>
      : <ServicesTable snapshot={snapshot} />}

      <Title order={5}>Bitrate by service</Title>
      <BitrateChart snapshot={snapshot} />

      {snapshot.datacasts.length > 0 && (
        <>
          <Title order={5}>Datacasts</Title>
          <Table verticalSpacing="xs">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Name</Table.Th>
                <Table.Th>Destination</Table.Th>
                <Table.Th ta="right">Bitrate</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {snapshot.datacasts.map((d) => (
                <Table.Tr key={d.address}>
                  <Table.Td>{d.name || "—"}</Table.Td>
                  <Table.Td>{d.address}</Table.Td>
                  <Table.Td ta="right">{d.bps > 0 ? bitrate(d.bps) : "—"}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </>
      )}

      {snapshot.certificates.length > 0 && (
        <>
          <Title order={5}>Signing certificates</Title>
          <CertificatesTable certificates={snapshot.certificates} />
        </>
      )}
    </Stack>
  );
}

interface SignalingCardProps {
  freqHz: number;
  snapshot: Signaling | null;
}

/** The station's ATSC 3.0 low level signaling and the traffic each service carries. */
export default function SignalingCard({ freqHz, snapshot }: SignalingCardProps) {
  const refresh = useRefreshSignaling(freqHz);
  return (
    <Paper withBorder p="md">
      <Group justify="space-between" mb="xs">
        <div>
          <Title order={4}>Broadcast signaling</Title>
          <Text size="sm" c="dimmed">
            {snapshot ? `Read ${ago(snapshot.captured)}` : "Not read yet"} · captured from each PLP selection during
            every survey
          </Text>
        </div>
        <Button
          variant="default"
          leftSection={<IconRefresh size={16} />}
          loading={refresh.isPending}
          onClick={() => refresh.mutate()}
        >
          Refresh
        </Button>
      </Group>
      {refresh.error && (
        <Alert color="red" mb="sm">
          {refresh.error.message}
        </Alert>
      )}
      {snapshot && <SnapshotView snapshot={snapshot} />}
    </Paper>
  );
}
