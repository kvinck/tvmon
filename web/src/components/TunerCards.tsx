import { Alert, Group, Paper, SimpleGrid, Text } from "@mantine/core";
import { useTuners } from "@/hooks/api/useTvmon";
import { Tuner } from "@/types/api";

function TunerCard({ tuner }: { tuner: Tuner }) {
  const st = tuner.status;
  const tuned = st !== null && st.channel !== "none";
  let who = "Idle";
  if (tuner.holder) who = `tvmon: ${tuner.holder}`;
  else if (tuned) who = tuner.target && tuner.target !== "none" ? `In use → ${tuner.target}` : "In use";
  return (
    <Paper withBorder p="sm">
      <Group justify="space-between">
        <Text fw={600} size="sm">
          Tuner {tuner.tuner}
        </Text>
        <Text size="xs" c="dimmed">
          {tuner.atsc3 ? "1.0 + 3.0" : "1.0"}
        </Text>
      </Group>
      <Text size="sm" truncate title={who}>
        {who}
      </Text>
      {tuned && (
        <>
          <Text size="xs" c="dimmed">
            {st.channel}
            {tuner.vchannel && tuner.vchannel !== "none" && ` · v${tuner.vchannel}`}
          </Text>
          <Group gap="sm">
            <Text size="xs">{st.signalDbm} dBm</Text>
            <Text size="xs">{st.lock === "none" ? "no lock" : `${st.snrDb.toFixed(1)} dB SNR`}</Text>
            <Text size="xs">SEQ {st.seqPct}%</Text>
          </Group>
        </>
      )}
      {tuner.error && (
        <Text size="xs" c="red">
          {tuner.error}
        </Text>
      )}
    </Paper>
  );
}

export default function TunerCards() {
  const { data, error } = useTuners();
  if (error) return <Alert color="red">{error.message}</Alert>;
  return (
    <SimpleGrid cols={{ base: 2, md: 4 }} spacing="sm">
      {data?.map((t) => (
        <TunerCard key={t.tuner} tuner={t} />
      ))}
    </SimpleGrid>
  );
}
