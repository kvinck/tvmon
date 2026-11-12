import { createTheme, mergeThemeOverrides } from "@mantine/core";
import { shadcnTheme } from "@/shadcn/theme";

export { shadcnCssVariableResolver as cssVariablesResolver } from "@/shadcn/cssVariableResolver";

export const COLOR_SCHEME_STORAGE_KEY = "tvmon-color-scheme";

// Geist is bundled by @fontsource-variable/geist under this family name.
const FONT = '"Geist Variable", system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';

export const theme = mergeThemeOverrides(
  shadcnTheme,
  createTheme({ fontFamily: FONT, headings: { fontFamily: FONT } }),
);

/**
 * Data colors. Standards are categorical identities and health uses the
 * reserved status colors, so the two never share a hue. The values are CSS
 * variables defined in style.css with separate light and dark steps.
 */
export const STANDARD_COLOR = {
  atsc1: "var(--tv-atsc1)",
  atsc3: "var(--tv-atsc3)",
  none: "var(--tv-nolock)",
} as const;

export const HEALTH_COLOR = {
  good: "var(--tv-good)",
  degraded: "var(--tv-warn)",
  failed: "var(--tv-crit)",
} as const;
