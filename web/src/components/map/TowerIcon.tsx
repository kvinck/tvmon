import { IconCircleDashed } from "@tabler/icons-react";
import { HEALTH_META } from "@/components/Badges";
import { HEALTH_COLOR } from "@/theme";
import { Health } from "@/types/api";
import { Tower } from "@/utils/geo";

/** A tower's worst health as an icon, color and label; null means no recent sample. */
export function towerStatus(health: Health | null) {
  if (health === null) return { Icon: IconCircleDashed, color: "var(--tv-nolock)", label: "No recent sample" };
  return { ...HEALTH_META[health], color: HEALTH_COLOR[health] };
}

/** A short marker label: the first callsign and how many more share the tower. */
export function towerLabel(tower: Tower): string {
  const first = tower.entries[0]?.site.callsign ?? "";
  return tower.entries.length > 1 ? `${first} +${tower.entries.length - 1}` : first;
}

/** Map marker content: the tower's status icon and label. Styled by .tv-tower in style.css. */
export function TowerPill({ tower }: { tower: Tower }) {
  const { Icon, color } = towerStatus(tower.health);
  return (
    <span className="tv-tower">
      <Icon size={16} color={color} aria-hidden />
      {towerLabel(tower)}
    </span>
  );
}
