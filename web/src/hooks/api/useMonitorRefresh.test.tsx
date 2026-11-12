import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { useMonitorRefresh } from "@/hooks/api/useTvmon";
import { MonitorStatus } from "@/types/api";

const status = (activity: string): MonitorStatus => ({
  activity,
  scan: null,
  lastSurvey: "2026-11-11T20:00:00Z",
  nextSurvey: null,
  intervalSeconds: 900,
  dwellSeconds: 5,
  tunerCount: 4,
  atsc3Tuners: [0, 1],
});

describe("useMonitorRefresh", () => {
  it("refetches stations as a survey moves between transmitters, before it completes", async () => {
    const queryClient = new QueryClient();
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    let fetches = 0;
    const { rerender } = renderHook(
      ({ current }: { current: MonitorStatus }) => {
        useMonitorRefresh(current);
        return useQuery({ queryKey: ["stations"], queryFn: () => ++fetches, staleTime: Infinity });
      },
      { wrapper, initialProps: { current: status("survey: RF 11 (1/14)") } },
    );
    await waitFor(() => expect(fetches).toBe(1));

    rerender({ current: status("survey: RF 12 (2/14)") });
    await waitFor(() => expect(fetches).toBe(2));
  });
});
