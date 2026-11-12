import { BarChart } from "@mantine/charts";
import { Paper, Text } from "@mantine/core";
import { StandardBadge } from "@/components/Badges";
import { STANDARD_COLOR } from "@/theme";
import { ScanPoint } from "@/types/api";
import { bandBars, SIGNAL_FLOOR_DBM } from "@/utils/band";
import { mhz } from "@/utils/format";

interface BandChartProps {
  points: ScanPoint[];
  /** RF channel being probed right now, marked while a scan runs. */
  scanning: number | null;
}

/** Signal power for every RF channel, colored by the standard that locked. */
export default function BandChart({ points, scanning }: BandChartProps) {
  const bars = bandBars(points);
  const byRF = new Map(bars.map((b) => [b.rf, b]));
  return (
    <BarChart
      h={280}
      data={bars}
      dataKey="rf"
      type="stacked"
      withLegend
      legendProps={{ verticalAlign: "bottom" }}
      series={[
        { name: "atsc1", label: "ATSC 1.0", color: STANDARD_COLOR.atsc1 },
        { name: "atsc3", label: "ATSC 3.0", color: STANDARD_COLOR.atsc3 },
        { name: "nolock", label: "No lock", color: STANDARD_COLOR.none },
      ]}
      xAxisLabel="RF channel"
      yAxisLabel="dBm"
      yAxisProps={{ tickFormatter: (v: number) => `${v + SIGNAL_FLOOR_DBM}`, width: 48 }}
      xAxisProps={{ interval: 0, tick: { fontSize: 11, fill: "var(--mantine-color-dimmed)" } }}
      barProps={{ radius: [4, 4, 0, 0], isAnimationActive: false }}
      referenceLines={
        scanning === null ? [] : [{ x: scanning, label: "Scanning", color: "var(--mantine-color-dimmed)" }]
      }
      tooltipProps={{
        content: ({ label }) => {
          const point = typeof label === "number" ? byRF.get(label)?.point : undefined;
          if (!point) return null;
          return (
            <Paper withBorder shadow="md" p="xs">
              <Text fw={600} size="sm">
                {point.signalDbm.toFixed(0)} dBm
              </Text>
              <Text size="xs" c="dimmed">
                RF {point.rfChannel} · {mhz(point.freqHz)}
              </Text>
              <StandardBadge standard={point.standard} />
              {point.standard && (
                <Text size="xs" c="dimmed">
                  SNR {point.snrDb.toFixed(1)} dB
                </Text>
              )}
            </Paper>
          );
        },
      }}
    />
  );
}
