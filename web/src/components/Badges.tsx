import { Box, Group, Text } from "@mantine/core";
import { IconAlertTriangleFilled, IconCircleCheckFilled, IconCircleXFilled } from "@tabler/icons-react";
import { HEALTH_COLOR, STANDARD_COLOR } from "@/theme";
import { Health, Standard } from "@/types/api";
import { STANDARD_LABEL } from "@/utils/format";

export const HEALTH_META = {
  good: { label: "Good", Icon: IconCircleCheckFilled },
  degraded: { label: "Degraded", Icon: IconAlertTriangleFilled },
  failed: { label: "Failed", Icon: IconCircleXFilled },
} as const;

/** Orders health from worst to best. */
export const HEALTH_RANK: Record<Health, number> = { failed: 0, degraded: 1, good: 2 };

/** Decode health as a status icon plus its label, never color alone. */
export function HealthBadge({ health, label }: { health: Health; label?: string }) {
  const { Icon, label: text } = HEALTH_META[health];
  return (
    <Group gap={4} wrap="nowrap" display="inline-flex">
      <Icon size={16} color={HEALTH_COLOR[health]} aria-hidden />
      <Text span size="sm">
        {label ?? text}
      </Text>
    </Group>
  );
}

/** Decode status of one PLP; null means it was not selected for decoding. */
export function PLPLockBadge({ locked }: { locked: boolean | null }) {
  if (locked === null) {
    return (
      <Text span size="sm" c="dimmed">
        not selected
      </Text>
    );
  }
  return <HealthBadge health={locked ? "good" : "failed"} label={locked ? "Decoding" : "Not decoding"} />;
}

export function Swatch({ color }: { color: string }) {
  return <Box w={10} h={10} bg={color} style={{ borderRadius: 2, flexShrink: 0 }} aria-hidden />;
}

/** Broadcast standard; null means nothing locked. */
export function StandardBadge({ standard }: { standard: Standard | null }) {
  return (
    <Group gap={6} wrap="nowrap" display="inline-flex">
      <Swatch color={standard ? STANDARD_COLOR[standard] : STANDARD_COLOR.none} />
      <Text span size="sm">
        {standard ? STANDARD_LABEL[standard] : "No lock"}
      </Text>
    </Group>
  );
}
