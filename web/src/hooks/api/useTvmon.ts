import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import {
  downloadCapture,
  downloadFCC,
  fetchAim,
  fetchDevice,
  fetchLineup,
  fetchSamples,
  fetchScan,
  fetchSignaling,
  fetchStations,
  fetchStatus,
  fetchTransmitterMap,
  fetchTransport,
  fetchTuners,
  fetchWatch,
  forgetStation,
  refreshSignaling,
  refreshTransport,
  requestScan,
  requestSurvey,
  setReceiver,
  startAim,
  startWatch,
  stopAim,
  stopWatch,
} from "@/services/tvmonApi";
import { MonitorStatus } from "@/types/api";

export const useDevice = () => useQuery({ queryKey: ["device"], queryFn: fetchDevice, staleTime: Infinity });

export const useStatus = () => useQuery({ queryKey: ["status"], queryFn: fetchStatus, refetchInterval: 2000 });

export const useTuners = () => useQuery({ queryKey: ["tuners"], queryFn: fetchTuners, refetchInterval: 2000 });

export const useStations = () => useQuery({ queryKey: ["stations"], queryFn: fetchStations, refetchInterval: 30_000 });

export const useStationSamples = (freqHz: number, hours: number) =>
  useQuery({
    queryKey: ["stations", freqHz, "samples", hours],
    queryFn: () => fetchSamples(freqHz, hours),
    refetchInterval: 60_000,
  });

export const useLineup = () => useQuery({ queryKey: ["lineup"], queryFn: fetchLineup, staleTime: 60_000 });

export const useScan = () => useQuery({ queryKey: ["scan"], queryFn: fetchScan });

/** Polls the aim session every second while the caller is mounted. */
export const useAim = () => useQuery({ queryKey: ["aim"], queryFn: fetchAim, refetchInterval: 1000 });

function scanKey(status: MonitorStatus | undefined): string {
  return status?.scan ? String(status.scan.done) : "";
}

/**
 * Invalidates data that the monitor's background work changes: the band scan
 * after every probed channel (so the scan page updates live), and stations
 * whenever the monitor moves on to its next step, which means it has just
 * stored a sample or a broadcast details snapshot.
 */
export function useMonitorRefresh(status: MonitorStatus | undefined) {
  const queryClient = useQueryClient();
  const previous = useRef<MonitorStatus | undefined>(undefined);

  useEffect(() => {
    const prev = previous.current;
    previous.current = status;
    if (!prev || !status) return;
    if (scanKey(prev) !== scanKey(status)) {
      void queryClient.invalidateQueries({ queryKey: ["scan"] });
      void queryClient.invalidateQueries({ queryKey: ["stations"] });
    }
    if (prev.activity !== status.activity || prev.lastSurvey !== status.lastSurvey) {
      void queryClient.invalidateQueries({ queryKey: ["stations"] });
    }
  }, [status, queryClient]);
}

export function useRequestScan() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: requestScan,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["status"] }),
  });
}

export function useRequestSurvey() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: requestSurvey,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["status"] }),
  });
}

export function useStartAim() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: startAim,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["aim"] });
      void queryClient.invalidateQueries({ queryKey: ["tuners"] });
    },
  });
}

export function useStopAim() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: stopAim,
    onSuccess: () => {
      queryClient.setQueryData(["aim"], null);
      void queryClient.invalidateQueries({ queryKey: ["tuners"] });
    },
  });
}

export function useForgetStation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: forgetStation,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["stations"] }),
  });
}

export const useCapture = () => useMutation({ mutationFn: downloadCapture });

export const useSignaling = (freqHz: number, enabled: boolean) =>
  useQuery({
    queryKey: ["stations", freqHz, "signaling"],
    queryFn: () => fetchSignaling(freqHz),
    enabled,
    refetchInterval: 60_000,
  });

export function useRefreshSignaling(freqHz: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => refreshSignaling(freqHz),
    onSuccess: (snapshot) => queryClient.setQueryData(["stations", freqHz, "signaling"], snapshot),
  });
}

export const useTransport = (freqHz: number, enabled: boolean) =>
  useQuery({
    queryKey: ["stations", freqHz, "transport"],
    queryFn: () => fetchTransport(freqHz),
    enabled,
    refetchInterval: 60_000,
  });

export function useRefreshTransport(freqHz: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => refreshTransport(freqHz),
    onSuccess: (snapshot) => queryClient.setQueryData(["stations", freqHz, "transport"], snapshot),
  });
}

/** Polls quickly while a session is starting, then slowly to notice it ending. */
export const useWatch = () =>
  useQuery({
    queryKey: ["watch"],
    queryFn: fetchWatch,
    refetchInterval: (query) => (query.state.data?.session && !query.state.data.session.ready ? 1000 : 5000),
  });

export function useStartWatch() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: startWatch,
    onSuccess: (state) => queryClient.setQueryData(["watch"], state),
  });
}

export function useStopWatch() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: stopWatch,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["watch"] }),
  });
}

export const useTransmitterMap = () =>
  useQuery({ queryKey: ["map"], queryFn: fetchTransmitterMap, refetchInterval: 60_000 });

export function useSetReceiver() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: setReceiver,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["map"] }),
  });
}

export function useDownloadFCC() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: downloadFCC,
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ["map"] }),
  });
}
