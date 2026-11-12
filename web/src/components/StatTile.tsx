import { Paper, Text } from "@mantine/core";

interface StatTileProps {
  label: string;
  value: string;
  unit?: string;
  foot?: string;
}

export default function StatTile({ label, value, unit, foot }: StatTileProps) {
  return (
    <Paper withBorder p="md">
      <Text size="sm" c="dimmed">
        {label}
      </Text>
      <Text fz={28} fw={600} lh={1.3}>
        {value}
        {unit && value !== "—" && (
          <Text span size="sm" c="dimmed" ml={4} fw={400}>
            {unit}
          </Text>
        )}
      </Text>
      {foot && (
        <Text size="xs" c="dimmed">
          {foot}
        </Text>
      )}
    </Paper>
  );
}
