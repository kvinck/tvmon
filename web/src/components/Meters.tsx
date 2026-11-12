import { Group, Progress, Text, Tooltip } from "@mantine/core";
import { HEALTH_COLOR } from "@/theme";
import { Summary } from "@/types/api";

interface MeterProps {
  value: number | undefined;
  /** Value shown at an empty and a full bar. */
  min: number;
  max: number;
  unit: string;
  digits?: number;
}

/** A measured value with a neutral bar showing where it falls on a fixed scale. */
export function Meter({ value, min, max, unit, digits = 1 }: MeterProps) {
  if (value === undefined) {
    return (
      <Text span size="sm" c="dimmed">
        —
      </Text>
    );
  }
  const pct = Math.min(100, Math.max(0, ((value - min) / (max - min)) * 100));
  return (
    <Group gap="xs" wrap="nowrap" justify="flex-end">
      <Text span size="sm" style={{ whiteSpace: "nowrap" }}>
        {value.toFixed(digits)} {unit}
      </Text>
      <Progress value={pct} color="var(--tv-meter)" size="sm" w={72} aria-hidden />
    </Group>
  );
}

/** Share of a period's samples that decoded cleanly, split by health. */
export function DecodeBar({ day }: { day: Summary }) {
  if (!day.samples) {
    return (
      <Text span size="sm" c="dimmed">
        —
      </Text>
    );
  }
  const share = (n: number) => (n / day.samples) * 100;
  return (
    <Tooltip label={`${day.good} good · ${day.degraded} degraded · ${day.failed} failed of ${day.samples}`}>
      <Group gap="xs" wrap="nowrap">
        <Progress.Root size="sm" w={96} aria-hidden>
          <Progress.Section value={share(day.good)} color={HEALTH_COLOR.good} />
          <Progress.Section value={share(day.degraded)} color={HEALTH_COLOR.degraded} />
          <Progress.Section value={share(day.failed)} color={HEALTH_COLOR.failed} />
        </Progress.Root>
        <Text span size="sm">
          {Math.round(share(day.good))}%
        </Text>
      </Group>
    </Tooltip>
  );
}
