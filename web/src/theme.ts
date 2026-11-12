import { createTheme } from "@mantine/core";

export const COLOR_SCHEME_STORAGE_KEY = "tvmon-color-scheme";

export const theme = createTheme({
  primaryColor: "blue",
  defaultRadius: "md",
  fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif',
});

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
