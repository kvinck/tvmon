import apiClient, { getApiErrorMessage } from "@/services/apiClient";
import { AimState, Device, LineupEntry, MonitorStatus, SamplesResponse, Scan, Station, Tuner } from "@/types/api";

async function get<T>(path: string, fallback: string): Promise<T> {
  try {
    const { data } = await apiClient.get<T>(path);
    return data;
  } catch (error) {
    throw new Error(getApiErrorMessage(error, fallback));
  }
}

async function send(method: "post" | "delete", path: string, fallback: string, body?: unknown): Promise<void> {
  try {
    await apiClient.request({ method, url: path, data: body });
  } catch (error) {
    throw new Error(getApiErrorMessage(error, fallback));
  }
}

export const fetchDevice = () => get<Device>("/device", "Failed to load device");
export const fetchStatus = () => get<MonitorStatus>("/status", "Failed to load status");
export const fetchTuners = () => get<Tuner[]>("/tuners", "Failed to load tuners");
export const fetchStations = () => get<Station[]>("/stations", "Failed to load stations");
export const fetchLineup = () => get<LineupEntry[]>("/lineup", "Failed to load lineup");
export const fetchScan = () => get<Scan | null>("/scan", "Failed to load band scan");
export const fetchAim = () => get<AimState | null>("/aim", "Failed to load aim session");

export const fetchSamples = (freqHz: number, hours: number) =>
  get<SamplesResponse>(`/stations/${freqHz}/samples?hours=${hours}`, "Failed to load samples");

export const requestScan = () => send("post", "/scan", "Failed to start band scan");
export const requestSurvey = () => send("post", "/survey", "Failed to start survey");
export const startAim = (freqHz: number) => send("post", "/aim", "Failed to start aiming", { freqHz });
export const stopAim = () => send("delete", "/aim", "Failed to stop aiming");
export const forgetStation = (freqHz: number) => send("delete", `/stations/${freqHz}`, "Failed to forget station");
