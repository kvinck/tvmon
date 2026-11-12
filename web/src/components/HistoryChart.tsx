import { LineChart } from "@mantine/charts";
import { Group, Paper, Stack, Text } from "@mantine/core";
import { HEALTH_META, HealthBadge } from "@/components/Badges";
import { HEALTH_COLOR } from "@/theme";
import { Health } from "@/types/api";
import { clock } from "@/utils/format";

export interface HistoryPoint {
  /** Unix milliseconds. */
  t: number;
  /** Null breaks the line, for readings without a lock. */
  v: number | null;
  health?: Health;
}

interface HistoryChartProps {
  name: string;
  unit: string;
  color: string;
  points: HistoryPoint[];
  /** Time window in Unix milliseconds, so ranges with sparse samples keep their scale. */
  domain: [number, number];
  digits?: number;
}

/**
 * One measurement over time. When the points carry decode health, each sample
 * is drawn as a dot in its status color, with a legend naming the statuses.
 */
export default function HistoryChart({ name, unit, color, points, domain, digits = 1 }: HistoryChartProps) {
  if (points.length === 0) {
    return (
      <Text c="dimmed" size="sm" py="xl" ta="center">
        No samples in this range yet.
      </Text>
    );
  }
  const byTime = new Map(points.map((p) => [p.t, p]));
  const withHealth = points.some((p) => p.health);
  const withDate = domain[1] - domain[0] > 36 * 3600e3;
  const dotRadius = points.length > 96 ? 2.5 : 4;

  return (
    <Stack gap="xs">
      <LineChart
        h={220}
        data={points}
        dataKey="t"
        series={[{ name: "v", color, label: name }]}
        curveType="linear"
        connectNulls={false}
        withDots={withHealth}
        valueFormatter={(v) => v.toFixed(digits)}
        xAxisProps={{
          type: "number",
          scale: "time",
          domain,
          tickFormatter: (t: number) => clock(t, withDate),
        }}
        yAxisProps={{ domain: ["auto", "auto"], width: 48, allowDecimals: digits > 0 }}
        lineProps={{
          isAnimationActive: false,
          dot: ({ cx, cy, index }) => {
            const health = points[index]?.health;
            if (cx === undefined || cy === undefined || !health) return <g key={index} />;
            return (
              <circle
                key={index}
                cx={cx}
                cy={cy}
                r={dotRadius}
                fill={HEALTH_COLOR[health]}
                stroke="var(--mantine-color-body)"
                strokeWidth={1}
              />
            );
          },
        }}
        tooltipProps={{
          content: ({ label }) => {
            const p = typeof label === "number" ? byTime.get(label) : undefined;
            if (!p) return null;
            return (
              <Paper withBorder shadow="md" p="xs">
                <Text fw={600} size="sm">
                  {p.v === null ? "No lock" : `${p.v.toFixed(digits)} ${unit}`}
                </Text>
                <Text size="xs" c="dimmed">
                  {name} · {clock(p.t, true)}
                </Text>
                {p.health && <HealthBadge health={p.health} />}
              </Paper>
            );
          },
        }}
      />
      {withHealth && (
        <Group gap="md">
          <Text size="xs" c="dimmed">
            Decode:
          </Text>
          {(Object.keys(HEALTH_META) as Health[]).map((h) => (
            <HealthBadge key={h} health={h} />
          ))}
        </Group>
      )}
    </Stack>
  );
}
