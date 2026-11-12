import {
  ActionIcon,
  Alert,
  AppShell,
  Badge,
  Button,
  Group,
  Stack,
  Tabs,
  Text,
  Title,
  useComputedColorScheme,
  useMantineColorScheme,
} from "@mantine/core";
import { IconMoon, IconSun } from "@tabler/icons-react";
import { Outlet, useLocation, useNavigate } from "react-router-dom";
import TunerCards from "@/components/TunerCards";
import { useDevice, useMonitorRefresh, useRequestScan, useRequestSurvey, useStatus } from "@/hooks/api/useTvmon";
import { MonitorStatus } from "@/types/api";
import { clock } from "@/utils/format";

export const TABS = [
  { path: "stations", label: "Stations" },
  { path: "scan", label: "Band scan" },
  { path: "aim", label: "Aim antenna" },
  { path: "map", label: "Map" },
  { path: "lineup", label: "Lineup" },
  { path: "watch", label: "Watch" },
] as const;

function activityText(status: MonitorStatus): string {
  if (status.activity === "idle" && status.nextSurvey) {
    return `idle · next survey ${clock(new Date(status.nextSurvey).getTime())}`;
  }
  return status.activity;
}

function ColorSchemeToggle() {
  const { setColorScheme } = useMantineColorScheme();
  const computed = useComputedColorScheme("light");
  const next = computed === "dark" ? "light" : "dark";
  return (
    <ActionIcon variant="default" size="lg" onClick={() => setColorScheme(next)} aria-label={`Use ${next} theme`}>
      {computed === "dark" ?
        <IconSun size={18} />
      : <IconMoon size={18} />}
    </ActionIcon>
  );
}

export default function Layout() {
  const navigate = useNavigate();
  const location = useLocation();
  const device = useDevice();
  const status = useStatus();
  const scan = useRequestScan();
  const survey = useRequestSurvey();
  useMonitorRefresh(status.data);

  const tab = TABS.find((t) => location.pathname.split("/")[1] === t.path)?.path ?? null;
  const mutationError = scan.error ?? survey.error;

  let deviceText = "Connecting…";
  if (device.data) {
    deviceText = `${device.data.FriendlyName} · ${device.data.DeviceID} · firmware ${device.data.FirmwareVersion}`;
  } else if (device.error) {
    deviceText = `Device unreachable: ${device.error.message}`;
  }

  return (
    <AppShell header={{ height: 60 }} padding="md">
      <AppShell.Header px="md">
        <Group h="100%" justify="space-between" wrap="nowrap">
          <Group gap="md" wrap="nowrap" miw={0}>
            <Title order={3}>tvmon</Title>
            <Text size="sm" c="dimmed" truncate visibleFrom="sm">
              {deviceText}
            </Text>
          </Group>
          <Group gap="sm" wrap="nowrap">
            <Badge variant="light" color="gray" size="lg" tt="none" visibleFrom="md">
              {status.data ? activityText(status.data) : "server unreachable"}
            </Badge>
            <Button variant="default" loading={survey.isPending} onClick={() => survey.mutate()}>
              Survey now
            </Button>
            <Button
              loading={scan.isPending}
              disabled={Boolean(status.data?.scan)}
              onClick={() => {
                scan.mutate();
                void navigate("/scan");
              }}
            >
              Band scan
            </Button>
            <ColorSchemeToggle />
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Main>
        <Stack gap="md">
          {mutationError && (
            <Alert
              color="red"
              withCloseButton
              onClose={() => {
                scan.reset();
                survey.reset();
              }}
            >
              {mutationError.message}
            </Alert>
          )}
          <TunerCards />
          <Tabs value={tab} onChange={(value) => value && void navigate(`/${value}`)}>
            <Tabs.List>
              {TABS.map((t) => (
                <Tabs.Tab key={t.path} value={t.path}>
                  {t.label}
                </Tabs.Tab>
              ))}
            </Tabs.List>
          </Tabs>
          <Outlet />
        </Stack>
      </AppShell.Main>
    </AppShell>
  );
}
