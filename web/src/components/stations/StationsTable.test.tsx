import { MantineProvider } from "@mantine/core";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import StationsTable from "@/components/stations/StationsTable";
import { Sample, Station } from "@/types/api";

const emptySummary = { samples: 0, good: 0, degraded: 0, failed: 0, snrDb: null, signalDbm: null, plps: [] };

function station(rfChannel: number, latest: Partial<Sample> | null): Station {
  return {
    freqHz: rfChannel * 1e6,
    rfChannel,
    standard: "atsc1",
    tsid: null,
    firstSeen: "2026-11-01T00:00:00Z",
    lastSeen: "2026-11-01T00:00:00Z",
    services: [],
    l1: null,
    latest: latest && {
      freqHz: rfChannel * 1e6,
      time: "2026-11-01T00:00:00Z",
      tuner: 0,
      locked: true,
      signalDbm: -50,
      snrDb: 20,
      snrMinDb: 20,
      seqPct: 100,
      seqMinPct: 100,
      demodBps: 0,
      plps: [],
      health: "good",
      ...latest,
    },
    day: emptySummary,
    plpGroups: [],
  };
}

function rfOrder(): number[] {
  const rows = within(screen.getAllByRole("rowgroup")[1]!).getAllByRole("row");
  return rows.map((row) => Number(within(row).getAllByRole("cell")[0]!.querySelector("strong")!.textContent));
}

describe("StationsTable", () => {
  beforeEach(() => localStorage.clear());

  it("sorts SNR best-first, then ascending, keeping stations without a reading last", async () => {
    const stations = [
      station(10, { snrDb: 20 }),
      station(11, { locked: false, snrDb: 0 }),
      station(12, { snrDb: 30 }),
      station(13, null),
    ];
    render(
      <MantineProvider>
        <StationsTable stations={stations} selected={null} onSelect={() => {}} emptyMessage="" />
      </MantineProvider>,
    );

    const header = screen.getByRole("button", { name: "SNR" });
    await userEvent.click(header);
    expect(rfOrder().slice(0, 2)).toEqual([12, 10]);
    expect(rfOrder().slice(2).sort()).toEqual([11, 13]);

    await userEvent.click(header);
    expect(rfOrder().slice(0, 2)).toEqual([10, 12]);
    expect(rfOrder().slice(2).sort()).toEqual([11, 13]);
  });
});
