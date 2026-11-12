import { Group, HoverCard, Stack, Text } from "@mantine/core";
import { IconAntenna } from "@tabler/icons-react";
import TowerDetails from "@/components/map/TowerDetails";
import { towerLabel, towerStatus } from "@/components/map/TowerIcon";
import { Health } from "@/types/api";
import { bearingText, distanceRings, mergeTowers, polarXY, Tower } from "@/utils/geo";

const RADIUS = 180;
const VIEW = 230;
const ICON = 16;
const LABEL_HEIGHT = 14;
// Geist at 12px averages about this wide per character; labels only need
// an estimate to keep from overlapping.
const CHAR_WIDTH = 6.8;

const COMPASS = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"];

interface Placed {
  tower: Tower;
  x: number;
  y: number;
  label: { x: number; y: number; anchor: "start" | "end" } | null;
}

interface Box {
  left: number;
  right: number;
  top: number;
  bottom: number;
}

const overlaps = (a: Box, b: Box) => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

/**
 * Positions towers by bearing and distance, and labels as many as fit
 * without overlapping, preferring towers with the most stations.
 */
function place(towers: Tower[], kmToPx: number): Placed[] {
  const xy = (t: Tower) => polarXY(t.bearingDeg ?? 0, (t.distanceKm ?? 0) * kmToPx);
  // Towers whose markers would overlap are the same aim, so they share one.
  const merged = mergeTowers(towers, (a, b) => {
    const p = xy(a);
    const q = xy(b);
    return Math.hypot(p.x - q.x, p.y - q.y) < ICON;
  });
  const placed: Placed[] = merged.map((tower) => ({ tower, ...xy(tower), label: null }));
  // Markers and the receiver at the center are off limits to labels.
  const taken: Box[] = [{ x: 0, y: 0 }, ...placed].map((p) => ({
    left: p.x - ICON / 2,
    right: p.x + ICON / 2,
    top: p.y - ICON / 2,
    bottom: p.y + ICON / 2,
  }));
  const byImportance = [...placed].sort(
    (a, b) => b.tower.entries.length - a.tower.entries.length || (a.tower.distanceKm ?? 0) - (b.tower.distanceKm ?? 0),
  );
  for (const p of byImportance) {
    const width = towerLabel(p.tower).length * CHAR_WIDTH;
    const top = p.y - LABEL_HEIGHT / 2;
    const toRight = { left: p.x + ICON / 2 + 4, right: p.x + ICON / 2 + 4 + width, top, bottom: top + LABEL_HEIGHT };
    const toLeft = { left: p.x - ICON / 2 - 4 - width, right: p.x - ICON / 2 - 4, top, bottom: top + LABEL_HEIGHT };
    const fits = (box: Box) => box.left >= -VIEW && box.right <= VIEW && !taken.some((t) => overlaps(t, box));
    if (fits(toRight)) {
      taken.push(toRight);
      p.label = { x: toRight.left, y: p.y, anchor: "start" };
    } else if (fits(toLeft)) {
      taken.push(toLeft);
      p.label = { x: toLeft.right, y: p.y, anchor: "end" };
    }
  }
  return placed;
}

const LEGEND: (Health | null)[] = ["good", "degraded", "failed", null];

/** Towers around the receiver by compass bearing and distance, for aiming an antenna. */
export default function PolarPlot({ towers }: { towers: Tower[] }) {
  const maxKm = Math.max(0, ...towers.map((t) => t.distanceKm ?? 0));
  const rings = distanceRings(maxKm);
  const kmToPx = RADIUS / rings[rings.length - 1]!;
  const placed = place(towers, kmToPx);

  return (
    <Stack gap="xs" align="center">
      <svg
        viewBox={`${-VIEW} ${-VIEW} ${VIEW * 2} ${VIEW * 2}`}
        style={{ width: "100%", maxWidth: 460, overflow: "visible" }}
        role="img"
        aria-label="Transmitter towers by bearing and distance from your antenna"
      >
        {rings.map((km) => (
          <g key={km}>
            <circle r={km * kmToPx} fill="none" stroke="var(--mantine-color-default-border)" />
            <text x={4} y={-km * kmToPx + 12} fontSize={11} fill="var(--mantine-color-dimmed)">
              {km} km
            </text>
          </g>
        ))}
        {COMPASS.map((name, i) => {
          const end = polarXY(i * 45, RADIUS);
          const label = polarXY(i * 45, RADIUS + 16);
          return (
            <g key={name}>
              <line
                x2={end.x}
                y2={end.y}
                stroke="var(--mantine-color-default-border)"
                strokeDasharray={i % 2 ? "2 4" : undefined}
              />
              <text
                x={label.x}
                y={label.y}
                textAnchor="middle"
                dominantBaseline="central"
                fontSize={12}
                fontWeight={i % 2 ? 400 : 600}
                fill="var(--mantine-color-dimmed)"
              >
                {name}
              </text>
            </g>
          );
        })}
        <IconAntenna x={-ICON / 2} y={-ICON / 2} size={ICON} color="var(--mantine-color-text)" aria-hidden />
        {placed.map(({ tower, x, y, label }) => {
          const { Icon, color, label: status } = towerStatus(tower.health);
          const callsigns = tower.entries.map((e) => e.site.callsign).join(", ");
          return (
            <HoverCard key={`${tower.point.lat},${tower.point.lon}`} openDelay={0} closeDelay={100} shadow="md">
              <HoverCard.Target>
                <g
                  style={{ cursor: "default" }}
                  aria-label={`${callsigns}: ${status}, ${tower.distanceKm?.toFixed(1)} km at ${bearingText(tower.bearingDeg ?? 0)}`}
                >
                  {/* A transparent hit target larger than the icon. */}
                  <circle cx={x} cy={y} r={14} fill="transparent" />
                  <circle cx={x} cy={y} r={ICON / 2 + 2} fill="var(--mantine-color-body)" />
                  <Icon x={x - ICON / 2} y={y - ICON / 2} size={ICON} color={color} aria-hidden />
                  {label && (
                    <text
                      x={label.x}
                      y={label.y}
                      textAnchor={label.anchor}
                      dominantBaseline="central"
                      fontSize={12}
                      fill="var(--mantine-color-text)"
                    >
                      {towerLabel(tower)}
                    </text>
                  )}
                </g>
              </HoverCard.Target>
              <HoverCard.Dropdown mah={360} style={{ overflowY: "auto" }}>
                <TowerDetails tower={tower} />
              </HoverCard.Dropdown>
            </HoverCard>
          );
        })}
      </svg>
      <Group gap="md" justify="center">
        <Text size="xs" c="dimmed">
          Worst health at each tower:
        </Text>
        {LEGEND.map((health) => {
          const { Icon, color, label } = towerStatus(health);
          return (
            <Group key={label} gap={4} wrap="nowrap">
              <Icon size={16} color={color} aria-hidden />
              <Text size="xs" c="dimmed">
                {label}
              </Text>
            </Group>
          );
        })}
      </Group>
    </Stack>
  );
}
