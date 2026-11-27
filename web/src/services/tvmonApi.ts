import apiClient, { getApiErrorMessage, getBlobErrorMessage } from "@/services/apiClient";
import {
  AimState,
  CaptureRequest,
  Device,
  FCCExport,
  GeoPoint,
  LineupEntry,
  MonitorStatus,
  SamplesResponse,
  Scan,
  Signaling,
  Station,
  TransmitterMap,
  TransportSnapshot,
  Tuner,
  WatchState,
} from "@/types/api";

async function get<T>(path: string, fallback: string): Promise<T> {
  try {
    const { data } = await apiClient.get<T>(path);
    return data;
  } catch (error) {
    throw new Error(getApiErrorMessage(error, fallback));
  }
}

async function send(method: "post" | "put" | "delete", path: string, fallback: string, body?: unknown): Promise<void> {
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

export const fetchSignaling = (freqHz: number) =>
  get<Signaling | null>(`/stations/${freqHz}/signaling`, "Failed to load signaling");

export async function refreshSignaling(freqHz: number): Promise<Signaling> {
  try {
    const { data } = await apiClient.post<Signaling>(`/stations/${freqHz}/signaling`);
    return data;
  } catch (error) {
    throw new Error(getApiErrorMessage(error, "Failed to read signaling"));
  }
}

export const fetchTransport = (freqHz: number) =>
  get<TransportSnapshot | null>(`/stations/${freqHz}/transport`, "Failed to load transport stream details");

export async function refreshTransport(freqHz: number): Promise<TransportSnapshot> {
  try {
    const { data } = await apiClient.post<TransportSnapshot>(`/stations/${freqHz}/transport`);
    return data;
  } catch (error) {
    throw new Error(getApiErrorMessage(error, "Failed to capture the transport stream"));
  }
}

export const requestScan = () => send("post", "/scan", "Failed to start band scan");
export const requestSurvey = () => send("post", "/survey", "Failed to start survey");
export const startAim = (freqHz: number) => send("post", "/aim", "Failed to start aiming", { freqHz });
export const stopAim = () => send("delete", "/aim", "Failed to stop aiming");
export const fetchWatch = () => get<WatchState>("/watch", "Failed to load the watch session");

export async function startWatch(vchannel: string): Promise<WatchState> {
  try {
    const { data } = await apiClient.post<WatchState>("/watch", { vchannel });
    return data;
  } catch (error) {
    throw new Error(getApiErrorMessage(error, "Failed to start the channel"));
  }
}

export const stopWatch = () => send("delete", "/watch", "Failed to stop the channel");

/** The live playlist; segment URLs in it resolve relative to this. */
export const WATCH_PLAYLIST_URL = "/api/watch/hls/index.m3u8";

export const forgetStation = (freqHz: number) => send("delete", `/stations/${freqHz}`, "Failed to forget station");

export interface CaptureFile {
  blob: Blob;
  filename: string;
}

/** Records a packet capture; resolves once the device finishes the requested duration. */
export async function downloadCapture({ freqHz, format, seconds, plps }: CaptureRequest): Promise<CaptureFile> {
  try {
    const response = await apiClient.get<Blob>(`/stations/${freqHz}/capture`, {
      params: { format, seconds, plps: plps.join(",") || undefined },
      responseType: "blob",
    });
    const disposition = String(response.headers["content-disposition"] ?? "");
    const filename = /filename="([^"]+)"/.exec(disposition)?.[1] ?? "capture.pcap";
    return { blob: response.data, filename };
  } catch (error) {
    throw new Error(await getBlobErrorMessage(error, "Capture failed"));
  }
}

export const fetchTransmitterMap = () => get<TransmitterMap>("/map", "Failed to load the transmitter map");

export const setReceiver = (point: GeoPoint) => send("put", "/receiver", "Failed to save your location", point);

/** Downloads the FCC's latest LMS export; takes several seconds to a few minutes. */
export async function downloadFCC(): Promise<FCCExport> {
  try {
    const { data } = await apiClient.post<FCCExport>("/fcc");
    return data;
  } catch (error) {
    throw new Error(getApiErrorMessage(error, "Failed to download FCC data"));
  }
}
