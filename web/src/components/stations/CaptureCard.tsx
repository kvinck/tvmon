import { Alert, Button, Group, Paper, Progress, SegmentedControl, Select, Stack, Text, Title } from "@mantine/core";
import { IconDownload } from "@tabler/icons-react";
import { useEffect, useState } from "react";
import { useCapture } from "@/hooks/api/useTvmon";
import { CaptureFormat, Station } from "@/types/api";
import { saveFile } from "@/utils/saveFile";

const FORMATS: { value: CaptureFormat; label: string }[] = [
  { value: "alp-pcap", label: "ALP" },
  { value: "ipv4-pcap", label: "IPv4" },
];

const DURATIONS = ["10", "30", "60"];

const plpLabel = (group: number[]) => `PLP ${group.join(" + ")}`;

/** Elapsed seconds while active, so a capture shows progress toward its fixed length. */
function useElapsed(active: boolean): number {
  const [elapsed, setElapsed] = useState(0);
  useEffect(() => {
    if (!active) return;
    const start = Date.now();
    setElapsed(0);
    const id = setInterval(() => setElapsed((Date.now() - start) / 1000), 250);
    return () => clearInterval(id);
  }, [active]);
  return elapsed;
}

/** Records an ALP or IPv4 packet capture on the DEV firmware for Wireshark. */
export default function CaptureCard({ station }: { station: Station }) {
  const [format, setFormat] = useState<CaptureFormat>("alp-pcap");
  const [seconds, setSeconds] = useState("10");
  const [group, setGroup] = useState<string | null>(station.plpGroups[0]?.join(",") ?? null);
  const capture = useCapture();
  const elapsed = useElapsed(capture.isPending);

  const start = () => {
    const plps = group ? group.split(",").map(Number) : [];
    capture.mutate(
      { freqHz: station.freqHz, format, seconds: Number(seconds), plps },
      { onSuccess: ({ blob, filename }) => saveFile(blob, filename) },
    );
  };

  return (
    <Paper withBorder p="md">
      <Title order={4}>Packet capture</Title>
      <Text size="sm" c="dimmed" mb="sm">
        Records ATSC link-layer (ALP) or IP packets from one PLP selection for Wireshark. Uses a free ATSC 3.0 tuner for
        the length of the capture.
      </Text>
      <Group align="flex-end" gap="sm">
        <Stack gap={4}>
          <Text size="sm" fw={500}>
            Format
          </Text>
          <SegmentedControl data={FORMATS} value={format} onChange={(v) => setFormat(v)} />
        </Stack>
        <Stack gap={4}>
          <Text size="sm" fw={500}>
            Seconds
          </Text>
          <SegmentedControl data={DURATIONS} value={seconds} onChange={setSeconds} />
        </Stack>
        <Select
          label="PLPs"
          w={160}
          data={station.plpGroups.map((g) => ({ value: g.join(","), label: plpLabel(g) }))}
          value={group}
          onChange={setGroup}
          placeholder="Device default"
          clearable
        />
        <Button leftSection={<IconDownload size={16} />} loading={capture.isPending} onClick={start}>
          Capture
        </Button>
      </Group>
      {capture.isPending && (
        <Stack gap={4} mt="md">
          <Text size="sm" c="dimmed">
            Capturing… {Math.min(Math.floor(elapsed), Number(seconds))} of {seconds} s
          </Text>
          <Progress value={Math.min(100, (elapsed / Number(seconds)) * 100)} aria-label="Capture progress" />
        </Stack>
      )}
      {capture.error && (
        <Alert color="red" mt="sm">
          {capture.error.message}
        </Alert>
      )}
    </Paper>
  );
}
