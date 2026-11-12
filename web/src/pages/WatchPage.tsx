import { Alert, Button, Group, Loader, Paper, Select, Stack, Text } from "@mantine/core";
import { IconPlayerStopFilled } from "@tabler/icons-react";
import Hls from "hls.js";
import { useEffect, useRef } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { StandardBadge } from "@/components/Badges";
import { useLineup, useStartWatch, useStopWatch, useWatch } from "@/hooks/api/useTvmon";
import { WATCH_PLAYLIST_URL } from "@/services/tvmonApi";
import { LineupEntry } from "@/types/api";
import { vchannelKey } from "@/utils/format";

/** Channels the server can tune: carried by a scanned transmitter and not DRM protected. */
function channelOptions(lineup: LineupEntry[]) {
  return lineup
    .filter((e) => e.freqHz !== null)
    .toSorted((a, b) => vchannelKey(a.GuideNumber) - vchannelKey(b.GuideNumber))
    .map((e) => ({
      value: e.GuideNumber,
      label: `${e.GuideNumber} ${e.GuideName}${e.DRM ? " (DRM)" : ""}`,
      disabled: e.DRM > 0,
    }));
}

/** Plays the server's live HLS playlist, with hls.js where Media Source Extensions exist and natively otherwise (Safari). */
function Player({ src }: { src: string }) {
  const ref = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    const video = ref.current;
    if (!video) return;
    // Browsers may refuse to autoplay with sound; fall back to muted.
    const play = () =>
      video
        .play()
        .catch(() => {
          video.muted = true;
          return video.play();
        })
        .catch(() => undefined);
    if (Hls.isSupported()) {
      const hls = new Hls({ liveSyncDurationCount: 2 });
      hls.on(Hls.Events.MANIFEST_PARSED, () => void play());
      hls.loadSource(src);
      hls.attachMedia(video);
      return () => hls.destroy();
    }
    video.src = src;
    void play();
    return () => {
      video.removeAttribute("src");
      video.load();
    };
  }, [src]);
  return (
    // The preview transcode does not carry captions, so there is no track to offer.
    // eslint-disable-next-line jsx-a11y/media-has-caption
    <video
      ref={ref}
      controls
      playsInline
      style={{ width: "100%", aspectRatio: "16 / 9", background: "black", borderRadius: 4 }}
    />
  );
}

export default function WatchPage() {
  const { vchannel } = useParams();
  const navigate = useNavigate();
  const lineup = useLineup();
  const watch = useWatch();
  const start = useStartWatch();
  const stop = useStopWatch();
  const startChannel = start.mutate;
  const requested = useRef<string | null>(null);

  const state = watch.data;
  const session = state?.session ?? null;

  // Start the channel in the URL once; a session that later ends on its own
  // is reported rather than restarted.
  useEffect(() => {
    if (!vchannel || !state?.available || requested.current === vchannel) return;
    requested.current = vchannel;
    if (state.session?.vchannel !== vchannel) startChannel(vchannel);
  }, [vchannel, state, startChannel]);

  const options = channelOptions(lineup.data ?? []);
  const playing = session !== null && session.vchannel === vchannel;

  return (
    <Stack gap="md">
      <Paper withBorder p="md">
        <Group justify="space-between" align="flex-end">
          <Select
            label="Channel"
            placeholder={lineup.isPending ? "Loading lineup…" : "Pick a channel"}
            w={320}
            searchable
            data={options}
            value={vchannel ?? null}
            onChange={(v) => v && void navigate(`/watch/${v}`)}
            nothingFoundMessage="No matching channel"
          />
          {session && (
            <Button
              variant="default"
              leftSection={<IconPlayerStopFilled size={16} />}
              loading={stop.isPending}
              onClick={() =>
                stop.mutate(undefined, {
                  onSuccess: () => {
                    requested.current = null;
                    void navigate("/watch");
                  },
                })
              }
            >
              Stop
            </Button>
          )}
        </Group>
        <Text size="sm" c="dimmed" mt="xs">
          A 480p preview transcoded on the server. It uses one tuner while playing and stops 30 seconds after the last
          viewer leaves.
        </Text>
      </Paper>

      {state && !state.available && (
        <Alert color="yellow">
          ffmpeg is not installed on the server, so channels cannot be played here. Install it (for example{" "}
          <code>apt install ffmpeg</code>) and restart tvmon.
        </Alert>
      )}
      {start.error && <Alert color="red">{start.error.message}</Alert>}
      {state?.error && !session && (
        <Alert color="red">
          <Group justify="space-between">
            <span>Playback stopped: {state.error}</span>
            {vchannel && (
              <Button size="xs" variant="default" onClick={() => startChannel(vchannel)}>
                Retry
              </Button>
            )}
          </Group>
        </Alert>
      )}
      {session && !playing && (
        <Alert color="blue">
          The server is now playing {session.vchannel} {session.name}.{" "}
          <Button size="xs" variant="default" onClick={() => void navigate(`/watch/${session.vchannel}`)}>
            Watch it
          </Button>
        </Alert>
      )}
      {playing && !session.audio && (
        <Alert color="yellow">
          No audio: this ATSC 3.0 channel uses AC-4 audio, which ffmpeg on the server cannot decode. Video only.
        </Alert>
      )}

      {playing && (
        <Paper withBorder p="md">
          <Group gap="sm" mb="sm">
            <Text fw={600}>
              {session.vchannel} {session.name}
            </Text>
            <StandardBadge standard={session.standard} />
          </Group>
          {session.ready ?
            <Player src={`${WATCH_PLAYLIST_URL}?session=${encodeURIComponent(session.started)}`} />
          : <Group gap="sm" py="xl" justify="center">
              <Loader size="sm" />
              <Text c="dimmed">Tuning and starting the transcoder…</Text>
            </Group>
          }
        </Paper>
      )}
      {start.isPending && !playing && (
        <Group gap="sm" py="xl" justify="center">
          <Loader size="sm" />
          <Text c="dimmed">Tuning {vchannel}…</Text>
        </Group>
      )}
    </Stack>
  );
}
