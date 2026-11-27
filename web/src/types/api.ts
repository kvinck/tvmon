// Shapes of the JSON served by internal/web. Field names and nullability
// mirror the Go types they are encoded from.

export type Standard = "atsc1" | "atsc3";
export type Health = "good" | "degraded" | "failed";

export interface TunerStatus {
  channel: string;
  lock: string;
  signalPct: number;
  signalDbm: number;
  snqPct: number;
  snrDb: number;
  seqPct: number;
  bps: number;
  pps: number;
}

export interface PLP {
  id: number;
  subframe: number;
  modulation: string;
  codeRate: string;
  layer: string;
  timeInterleaver: string;
  lls: boolean;
  /** Null when the PLP was not selected for decoding. */
  locked: boolean | null;
}

export interface Service {
  program: number;
  vchannel: string;
  name: string;
  encrypted: boolean;
}

export interface Sample {
  freqHz: number;
  time: string;
  tuner: number;
  locked: boolean;
  signalDbm: number;
  snrDb: number;
  snrMinDb: number;
  seqPct: number;
  seqMinPct: number;
  demodBps: number;
  plps: PLP[];
  health: Health;
}

export interface Range {
  min: number;
  avg: number;
  max: number;
}

export interface PLPSummary {
  id: number;
  modulation: string;
  codeRate: string;
  selected: number;
  locked: number;
  minLockSnrDb: number | null;
  maxFailSnrDb: number | null;
}

export interface Summary {
  samples: number;
  good: number;
  degraded: number;
  failed: number;
  snrDb: Range | null;
  signalDbm: Range | null;
  plps: PLPSummary[];
}

export interface L1Basic {
  version: number;
  llsFlag: boolean;
  returnChannel: boolean;
  mimoScatteredPilot: boolean;
  numSubframes: number;
  preambleSymbols: number;
  preambleReducedCarriers: number;
  timeInfo: string;
  paprReduction: string;
  frameLengthMode: string;
  l1DetailBytes: number;
  l1DetailFecType: number;
  firstSubframe: {
    mimo: boolean;
    miso: string;
    fftSize: string;
    reducedCarriers: number;
    guardInterval: string;
    ofdmSymbols: number;
    pilotPattern: string;
    pilotBoost: number;
  };
}

export interface Station {
  freqHz: number;
  rfChannel: number;
  standard: Standard;
  /** ATSC 1.0 TSID or ATSC 3.0 BSID; null until received. */
  tsid: number | null;
  firstSeen: string;
  lastSeen: string;
  services: Service[];
  l1: L1Basic | null;
  /** Most recent sample in the last 24 hours. */
  latest: Sample | null;
  day: Summary;
  /** PLP selections that decode together; empty for ATSC 1.0 or before the first sample. */
  plpGroups: number[][];
}

export interface TransportStream {
  pid: number;
  type: number;
  codec: string;
  languages?: string[];
  captions?: { language: string; digital: boolean; number: number }[];
  video?: {
    width: number;
    height: number;
    frameRate?: number;
    aspectRatio?: string;
    chroma?: string;
    progressive?: boolean;
    headerBps?: number;
  };
  audio?: { sampleRate: number; channelLayout: string; headerBps: number };
}

export interface TransportSnapshot {
  captured: string;
  tsid: number;
  patVersion: number;
  packets: number;
  bitrate: number;
  continuityErrors: number;
  transportErrors: number;
  crcFailures: number;
  programs: {
    number: number;
    channel?: string;
    name?: string;
    sourceId?: number;
    pmtPid: number;
    pcrPid?: number;
    streams: TransportStream[];
    packets: number;
  }[];
  pids: { id: number; label?: string; packets: number }[];
  tables: { id: number; name: string; sections: number; crcFailures: number }[];
}

export type CaptureFormat = "alp-pcap" | "ipv4-pcap";

export interface CaptureRequest {
  freqHz: number;
  format: CaptureFormat;
  seconds: number;
  /** Empty lets the device pick its default PLP. */
  plps: number[];
}

export interface SamplesResponse {
  samples: Sample[];
  summary: Summary;
}

export interface ScanPoint {
  rfChannel: number;
  freqHz: number;
  /** Null when nothing locked. */
  standard: Standard | null;
  signalDbm: number;
  snrDb: number;
}

export interface Scan {
  id: number;
  started: string;
  finished: string | null;
  points: ScanPoint[];
}

export interface ScanProgress {
  /** RF channels whose result is recorded. */
  done: number;
  total: number;
  /** RF channels being probed right now, one per busy tuner. */
  probing: number[];
}

export interface MonitorStatus {
  activity: string;
  scan: ScanProgress | null;
  lastSurvey: string | null;
  nextSurvey: string | null;
  intervalSeconds: number;
  dwellSeconds: number;
  tunerCount: number;
  atsc3Tuners: number[];
}

export interface Tuner {
  tuner: number;
  atsc3: boolean;
  status: TunerStatus | null;
  vchannel: string;
  target: string;
  /** What tvmon is using the tuner for, or "". */
  holder: string;
  error?: string;
}

export interface Device {
  FriendlyName: string;
  ModelNumber: string;
  FirmwareName: string;
  FirmwareVersion: string;
  DeviceID: string;
  TunerCount: number;
}

export interface LineupEntry {
  GuideNumber: string;
  GuideName: string;
  VideoCodec: string;
  AudioCodec: string;
  HD: number;
  DRM: number;
  SignalStrength: number;
  SignalQuality: number;
  freqHz: number | null;
  rfChannel: number | null;
  standard: Standard | null;
}

export interface AimReading {
  time: string;
  status: TunerStatus;
  plps: PLP[];
}

export interface AimState {
  freqHz: number;
  rfChannel: number;
  standard: Standard;
  tuner: number;
  started: string;
  readings: AimReading[];
}

export type FlowOwner = "signaling" | "service" | "datacast" | "unknown";

/** A service from the station's ATSC 3.0 Service List Table. */
export interface SignalingService {
  id: number;
  major: number;
  minor: number;
  shortName: string;
  category: string;
  /** Has encrypted (DRM) components. */
  protected: boolean;
  hidden: boolean;
  broadbandRequired: boolean;
  globalId: string;
  /** "ROUTE", "MMT", or "" for a service with no broadcast signaling. */
  protocol: string;
  /** Where its signaling is broadcast, as "ip:port". */
  sls: string | null;
  bps: number;
  /** Indexes into Signaling.groups where its traffic was seen. */
  groups: number[];
}

export interface SignalingGroup {
  plps: number[];
  seconds: number;
  bps: number;
  /** Why the capture failed, or "". */
  error: string;
}

export interface SignalingFlow {
  address: string;
  group: number;
  bps: number;
  owner: FlowOwner;
  serviceId: number | null;
  name: string;
}

export interface SigningCertificate {
  subject: string;
  organization: string;
  issuer: string;
  notBefore: string;
  notAfter: string;
}

export interface Datacast {
  name: string;
  address: string;
  bps: number;
}

export interface LLSTableInfo {
  name: string;
  version: number;
  signed: boolean;
}

/** A station's ATSC 3.0 low level signaling and traffic, from one capture per PLP selection. */
export interface Signaling {
  captured: string;
  groups: SignalingGroup[];
  bsid: number | null;
  services: SignalingService[];
  systemTime: { leapSeconds: number; localOffset: string } | null;
  certificates: SigningCertificate[];
  datacasts: Datacast[];
  flows: SignalingFlow[];
  tables: LLSTableInfo[];
  errors: string[];
}

/** The channel being transcoded for the browser. */
export interface WatchSession {
  vchannel: string;
  name: string;
  standard: Standard;
  /** False for ATSC 3.0 when the server's ffmpeg cannot decode AC-4. */
  audio: boolean;
  started: string;
  /** The playlist exists and can be loaded. */
  ready: boolean;
}

export interface WatchState {
  /** False when ffmpeg is not installed on the server. */
  available: boolean;
  ac4: boolean;
  session: WatchSession | null;
  /** Why the last session ended on its own, or "". */
  error: string;
}

export interface GeoPoint {
  lat: number;
  lon: number;
}

/** LMS service codes: full power, Class A, low power and translator. */
export type FCCService = "DTV" | "DCA" | "LPD" | "LPT";

/** One licensed transmitting antenna of an FCC facility, placed relative to the receiver. */
export interface FCCSite {
  facilityId: number;
  callsign: string;
  service: FCCService;
  rfChannel: number;
  city: string;
  state: string;
  tsid: number | null;
  atsc3: boolean;
  point: GeoPoint;
  erpKw: number | null;
  haatM: number | null;
  /** Null until the receiver's location is set. */
  distanceKm: number | null;
  bearingDeg: number | null;
}

export interface FCCExport {
  /** The LMS export's publication date. */
  dated: string;
  downloaded: string;
  sites: number;
}

export interface MapTransmitter {
  freqHz: number;
  /** The matched facility's sites; empty when nothing matched. */
  sites: FCCSite[];
}

export interface TransmitterMap {
  receiver: GeoPoint | null;
  /** Null until FCC data has been downloaded. */
  fcc: FCCExport | null;
  transmitters: MapTransmitter[];
}
