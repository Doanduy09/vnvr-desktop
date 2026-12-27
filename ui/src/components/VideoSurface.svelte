<script lang="ts" module>
  /** login: the device refused the stored user name or password; locked: it
   *  locked the account after failed logins. Both retry slowly. */
  export type SurfaceStatus = 'connecting' | 'playing' | 'reconnecting' | 'offline' | 'login' | 'locked';
</script>

<script lang="ts">
  import { paintVideo } from '../lib/paintVideo.ts';
  // One live stream in a <video>. Opens a track with live.open, plays it over
  // WebRTC (H.264) or MSE (H.265), reopens with a fresh ticket when the core
  // reports `reconnecting` or the player fails, and closes the track on unmount.
  import { onDestroy, untrack } from 'svelte';
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw';
  import VideoOff from '@lucide/svelte/icons/video-off';
  import { canPlayHevc, plan } from '../lib/video/codec.ts';
  import { addReport } from '../lib/video/reports.ts';
  import { decoding } from '../lib/video/decoding.svelte.ts';
  import { toast } from '../lib/toast.svelte.ts';
  import { keyOf } from '../lib/wall.ts';
  import { t } from '../lib/i18n.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { OPEN_TIMEOUT_MS, quickReopen, retryDelay, STEADY_MS, type RetryKind } from '../lib/video/retry.ts';
  import { app } from '../lib/app.svelte.ts';
  import { createPlayer, type Player } from '../lib/video/player.ts';
  import { CLOSED, NO_VIDEO, supportedCodecs, UNSUPPORTED } from '../lib/video/mse.ts';
  import { graphics, HISTORY, STUCK_MS, videoReport, type VideoStep } from '../lib/video/diag.ts';
  import { updates } from '../lib/updates.svelte.ts';
  import type { PictureZoom } from '../lib/zoom.svelte.ts';
  import { saveThumbFromVideo } from '../lib/thumbs.ts';
  import { ErrorCode, RpcError, type Codec, type StreamKind } from '../core/index.ts';

  interface Props {
    /** Plays the stream's audio. */
    sound?: boolean;
    /** Set while the open stream carries audio. */
    hasSound?: boolean;
    deviceId: string;
    channel: number;
    stream: StreamKind;
    status?: SurfaceStatus;
    codec?: Codec;
    /** 'standard' when a remote Hub sends standard quality (its plan's HD remote viewing is used up). */
    quality?: '' | 'standard';
    /** Received bitrate in kbit/s, updated every second (0 until known). */
    kbps?: number;
    /** fill stretches the picture to the tile; contain keeps its aspect ratio. */
    fit?: 'fill' | 'contain';
    /** The camera's own aspect ratio (from the main stream). The sub stream is
     *  often 4:3 or D1 even on a 16:9 camera, so 'contain' uses this, not the
     *  decoded size. */
    aspect?: number;
    /** Set to replay recordings from this RFC 3339 instant instead of live. */
    playbackStart?: string;
    /** Replay speed (1, 2, 4, 8). */
    speed?: number;
    /** Live only: store the first frame as this channel's last picture. */
    thumbKey?: string;
    /** The core track this surface plays, for clip recording (null between tracks). */
    track?: string | null;
    /** True once a video frame is actually on screen (status can say playing a moment earlier). */
    shown?: boolean;
    /** True once the surface holds a picture: it stays up while the video is opened again. */
    held?: boolean;
    zoom?: PictureZoom;
    /** True once a recording was given up on; the person decides what next. */
    failed?: boolean;
    /** False: the parent draws its own message for `failed`. */
    notice?: boolean;
    /** Set once a video has had no picture for a while: the text to send to the VNVR team. */
    report?: (() => string) | null;
    /** This computer cannot play H.265: 'converted' it arrives as H.264, 'sub'
     *  the SD stream plays instead, 'none' nothing can. */
    fallback?: '' | 'converted' | 'sub' | 'none';
  }
  let { deviceId, channel, stream, status = $bindable('connecting'), codec = $bindable(''), quality = $bindable(''), kbps = $bindable(0), fit = 'fill', aspect, playbackStart, speed = 1, thumbKey, track = $bindable(null), shown = $bindable(false), zoom, failed = $bindable(false), notice = true, held = $bindable(false), sound = false, hasSound = $bindable(false), report = $bindable(null), fallback = $bindable('') }: Props = $props();

  /** The frame on screen as a full-size JPEG (base64, no data: prefix), or null before the first frame. */
  export function frameJpeg(): string | null {
    if (!video?.videoWidth) return null;
    const c = document.createElement('canvas');
    c.width = video.videoWidth;
    c.height = video.videoHeight;
    c.getContext('2d')!.drawImage(video, 0, 0);
    return c.toDataURL('image/jpeg', 0.92).split(',')[1] ?? null;
  }

  /** Seconds the picture on screen runs behind what was received. */
  export function lag(): number {
    return player?.lag?.() ?? 0;
  }

  // Bitrate: bytes received over the last second.
  let lastBytes = 0;
  $effect(() => {
    const id = setInterval(() => {
      const b = player?.bytesReceived?.() ?? 0;
      kbps = b >= lastBytes ? Math.round(((b - lastBytes) * 8) / 1000) : 0;
      lastBytes = b;
    }, 1000);
    return () => clearInterval(id);
  });

  /** H.265 played this long: a decoder that cannot fails at once. */
  const WORKS_MS = 10_000;
  /** Give up on a track that has not started playing after this long. */
  const START_TIMEOUT_MS = 15000;
  /** Converting is tried with the graphics hardware, then without (transcode.go). */
  const CONVERT_TIMEOUT_MS = 40_000;
  /** This many short-lived videos in a row offer the report, picture or not. */
  const UNSTABLE = 3;

  let video = $state<HTMLVideoElement>() as HTMLVideoElement;
  let player: Player | null = null;
  let trackId: string | null = null;
  let attempt = 0;
  let playingSince = 0;
  let reason = $state('');
  /** Set once a start has failed: the next live.open checks the login. */
  let check = false;
  /** Why the video is opened again, for the core's log. */
  let again = '';
  let generation = 0;
  let retryTimer: ReturnType<typeof setTimeout> | undefined;

  const core = app.core!;

  const key = $derived(keyOf(deviceId, channel));
  /** The user's choice for this camera; it is done as said, and a failure is told. */
  const how = $derived(decoding.of(key));

  // For the report on a video that does not show (lib/video/diag.ts).
  let history: string[] = [];
  let tries = 0;
  let since = Date.now();
  let stuck = $state(false);
  /** Times in a row the video broke off soon after it started. */
  let restarts = $state(0);
  $effect(() => {
    void deviceId;
    void channel;
    void stream;
    void playbackStart;
    void speed;
    void how;
    stuck = false;
    history = [];
    tries = 0;
    restarts = 0;
  });
  // Counts across retries: only a picture, or another video, starts it again.
  $effect(() => {
    void deviceId;
    void channel;
    void stream;
    void playbackStart;
    void speed;
    void how;
    if (shown) {
      stuck = false;
      return;
    }
    since = Date.now();
    const id = setTimeout(() => (stuck = true), STUCK_MS);
    return () => clearTimeout(id);
  });

  // H.265 chosen by the user that plays well after all: auto may use it again.
  $effect(() => {
    if (!shown || how !== 'direct') return;
    const k = key;
    const id = setTimeout(() => {
      if (player?.isHevc?.()) decoding.forget(k);
    }, WORKS_MS);
    return () => clearTimeout(id);
  });

  $effect(() => {
    if (!shown || restarts === 0) return;
    const id = setTimeout(() => (restarts = 0), STEADY_MS);
    return () => clearTimeout(id);
  });

  const stepNow = (): VideoStep => (player ? (player.step?.() ?? 'format') : 'service');

  /** What the video did so far, to copy and send; works at any time. */
  function reportText(): string {
    // Between two tries there is no player: the last failure says where.
    const last = history.at(-1)?.split(' ')[1]?.replace(':', '') as VideoStep | undefined;
    const step = player || !last ? stepNow() : last;
    const MS = window.MediaSource;
    const q = video.getVideoPlaybackQuality?.();
    return videoReport({
      version: updates.appVersion,
      userAgent: navigator.userAgent,
      gpu: graphics(),
      codecs: MS ? supportedCodecs((m) => MS.isTypeSupported(m)) : 'no MediaSource',
      stream: used,
      codec,
      converted: converting,
      chosen: how,
      playback: !!playbackStart,
      step,
      status,
      attempts: tries,
      seconds: shown ? 0 : Math.round((Date.now() - since) / 1000),
      player: player?.detail?.() ?? '',
      video: `state ${video.readyState}, ${video.videoWidth}x${video.videoHeight}, at ${video.currentTime.toFixed(1)}, frames ${q?.totalVideoFrames ?? '?'}, paused ${video.paused}, error ${video.error ? `${video.error.code} ${video.error.message}` : 0}`,
      history,
    });
  }

  // A video that says it is offline has given up for now: no need to wait.
  $effect(() => {
    const due = !shown && !failed && fallback !== 'none' && status !== 'login' && status !== 'locked' && (stuck || status === 'offline');
    report = due || restarts >= UNSTABLE ? reportText : null;
  });

  $effect(() => addReport(key, !!playbackStart, reportText));

  const unsubscribe = core.onStreamState((s) => {
    if (s.trackId !== trackId) return;
    if (s.state === 'playing') {
      playing();
    } else if (s.state === 'reconnecting') {
      reopen('reconnecting', '', 'the core replaced the source');
    } else if (s.state === 'offline') {
      reopen('offline');
    }
  });

  /** Streams found to be H.265 although the device did not say so. */
  const h265 = new Set<StreamKind>();
  /** Streams the core could not convert. */
  const unconverted = new Set<StreamKind>();
  /** The stream really opened. */
  let used: StreamKind = 'main';
  let converting = false;

  /** Whether H.265 of this stream is to be played as it comes. */
  const playsHevc = (s: StreamKind) => how === 'direct' || (how === 'auto' && decoding.plays(key, s));
  /** The user was told that the choice does not work. */
  let told = false;

  /** Offers the way back when the user's own choice does not work here. */
  function tellChoiceFailed(): void {
    if (told || how === 'auto') return;
    told = true;
    const k = key;
    const name = app.lookup(k).channel?.name ?? '';
    toast(how === 'direct' ? t('{name}: this computer cannot play its H.265 directly.', { name }) : t('{name}: its H.265 could not be converted.', { name }), {
      kind: 'danger',
      ms: 20_000,
      action: { label: t('Use Auto (recommended)'), run: () => decoding.set(k, 'auto') },
    });
  }

  /** Opens again by another plan: what was tried cannot be shown here. */
  function replan(): void {
    teardown();
    status = 'connecting';
    void open(generation);
  }

  /** The player or the core says the H.265 of the open stream does not get through. */
  function failedH265(): void {
    if (converting || h265.has(used)) tellChoiceFailed();
    if (converting || h265.has(used)) unconverted.add(used);
    h265.add(used);
    replan();
  }

  /**
   * The player failed: whether that was this computer's H.265 decoder, which
   * will not take the stream next time either.
   */
  function undecodable(p: Player, msg: string): boolean {
    if (converting || !p.isHevc?.()) return false;
    const code = msg === UNSUPPORTED ? 4 : (video.error?.code ?? 0);
    if (code !== 3 && code !== 4 && (msg === CLOSED || p.step?.() !== 'decode')) return false;
    return decoding.failed(key, used, {
      code,
      pictures: !!video.getVideoPlaybackQuality?.().totalVideoFrames,
      steady: !!playingSince && Date.now() - playingSince >= STEADY_MS,
    });
  }

  /** Opens the H.265 that does not decode here converted instead. */
  function convertInstead(why: string): void {
    if (how === 'direct') {
      tellChoiceFailed();
      return reopen('reconnecting', '', `${why}; H.265 as it is was chosen`);
    }
    note(`${why}; not played as it is again`);
    playingSince = 0;
    h265.add(used);
    replan();
  }

  /** Keeps a failure for the report and for the core's log. */
  function note(why: string): void {
    const step = stepNow();
    const played = playingSince ? Date.now() - playingSince : 0;
    history = [...history, `${new Date().toLocaleTimeString('en-GB')} ${step}: ${why}`].slice(-HISTORY);
    // The core logs this with the next try.
    again = `${step}: ${why}, after ${Math.round(played / 1000)} s`;
  }

  function unplayable(): void {
    // The webview does say it plays H.265: no last word, start over later.
    if (canPlayHevc()) {
      decoding.forget(key);
      h265.clear();
      unconverted.clear();
      return reopen('offline', '', 'H.265 neither decoded nor converted');
    }
    teardown();
    fallback = 'none';
    status = 'offline';
    if (playbackStart) failed = true;
  }

  async function open(gen: number): Promise<void> {
    const found = app.lookup(key).channel;
    const next = plan(stream, (k) => h265.has(k) || found?.[k]?.codec === 'h265', playsHevc, (k) => unconverted.has(k));
    if (!next) return unplayable();
    used = next.stream;
    converting = next.transcode;
    fallback = used !== stream ? 'sub' : converting ? 'converted' : '';
    const transcode = converting ? { transcode: true } : {};
    tries++;
    try {
      const opening = playbackStart
        ? core.openPlayback({ deviceId, channel, stream: used, start: playbackStart, ...transcode, ...(speed > 1 ? { speed } : {}) })
        : core.openLive({ deviceId, channel, stream: used, ...transcode, ...(check ? { check } : {}), ...(again ? { again } : {}) });
      const ticket = await within(opening, OPEN_TIMEOUT_MS);
      if (ticket === 'timeout') {
        // A track that opens after all is nobody's: close it.
        void opening.then((t) => core.closeLive(t.trackId)).catch(() => undefined);
        if (gen === generation) reopen('offline', t('The device did not answer in time.'), 'live.open did not answer');
        return;
      }
      if (gen !== generation) {
        void core.closeLive(ticket.trackId).catch(() => undefined);
        return;
      }
      trackId = ticket.trackId;
      track = trackId;
      // H.265 that would arrive as it is: ask again, converted or another stream.
      if (ticket.codec === 'h265' && !playsHevc(used) && !ticket.converted) return failedH265();
      watchFirstFrame(gen);
      codec = ticket.codec;
      quality = ticket.quality ?? '';
      const p = createPlayer(ticket, video, (msg) => {
        if (gen !== generation) return;
        // The core's own words (stream/transcode.go), or the gateway's when
        // it has no H.265 to send. Sound alone means the same: the camera's
        // video is not what it said (ONVIF cannot say H.265).
        if (converting && msg.includes('stream: convert:')) return failedH265();
        if (!converting && (msg.includes('H265') || msg === NO_VIDEO) && !playsHevc(used)) return failedH265();
        const why = p.detail ? `${msg} (${p.detail()})` : msg;
        // Without a decoder the gateway has nothing to send: the choice cannot work.
        if (how === 'direct' && (msg.includes('H265') || msg === NO_VIDEO)) tellChoiceFailed();
        if (undecodable(p, msg)) return convertInstead(why);
        reopen('reconnecting', '', why);
      }, !playbackStart);
      player = p;
      const res = await within(p.start().then(() => 'ok' as const), converting ? CONVERT_TIMEOUT_MS : START_TIMEOUT_MS);
      if (gen !== generation) return;
      if (res === 'timeout') {
        reopen('offline', t('The device did not answer in time.'), `no video in time (${p.detail?.() ?? ''})`);
        return;
      }
      if (p.isHevc?.()) {
        decoding.saw(key);
        // On record as something else, so it was not asked for converted.
        if (how === 'converted' && !converting) {
          h265.add(used);
          return replan();
        }
      }
      hasSound = p.hasAudio?.() ?? false;
      captureOnce(gen);
      if (gen !== generation) return;
      playing();
    } catch (e) {
      if (gen !== generation) return;
      if (player && e instanceof Error && e.message === UNSUPPORTED && undecodable(player, e.message)) return convertInstead(e.message);
      const err = RpcError.from(e);
      if (err.code === ErrorCode.DeviceAuth || err.code === ErrorCode.DeviceLocked) {
        reopen(err.code === ErrorCode.DeviceAuth ? 'login' : 'locked', errorText(e));
        return;
      }
      const offline = err.code === ErrorCode.Unreachable || err.code === ErrorCode.NotFound;
      // The player's own errors reach errorText as "cannot reach the service":
      // the log keeps what really failed.
      const own = e instanceof Error && !(e instanceof RpcError) ? e.message : undefined;
      reopen(offline ? 'offline' : 'reconnecting', errorText(e), own);
    }
  }

  // One picture per opened stream, taken when the first frame is on screen.
  function captureOnce(gen: number): void {
    if (!thumbKey || playbackStart) return;
    const key = thumbKey;
    const grab = () => {
      if (gen === generation) saveThumbFromVideo(key, video);
    };
    if (video.readyState >= 2) setTimeout(grab, 300);
    else video.addEventListener('loadeddata', () => setTimeout(grab, 300), { once: true });
  }

  /** `work`, or 'timeout' after `ms`. */
  function within<T>(work: Promise<T>, ms: number): Promise<T | 'timeout'> {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const late = new Promise<'timeout'>((r) => (timer = setTimeout(() => r('timeout'), ms)));
    return Promise.race([work, late]).finally(() => clearTimeout(timer));
  }

  function playing(): void {
    status = 'playing';
    check = false;
    playingSince ||= Date.now();
  }

  // Marks the surface shown when the first decoded frame reaches the screen,
  // so the last picture can stay up until then instead of a black gap.
  function watchFirstFrame(gen: number): void {
    // Wait one more frame after the first: WebKit can report a different size
    // (sample aspect ratio applied) right after the first frame, and the video
    // stays hidden until its final size is in place, so no squeeze is seen.
    const done = () => {
      if (gen === generation && video.videoWidth) shown = held = true;
    };
    const v = video as HTMLVideoElement & { requestVideoFrameCallback?: (cb: () => void) => number };
    if (v.requestVideoFrameCallback) {
      v.requestVideoFrameCallback(() => {
        v.requestVideoFrameCallback!(() => requestAnimationFrame(done));
        setTimeout(done, 400); // a paused or slow stream may not send a second frame soon
      });
    } else video.addEventListener('playing', () => setTimeout(done, 250), { once: true });
  }

  /** Tears down the current track and, unless it is time to stop, opens a new one. */
  function reopen(next: RetryKind, why = '', log = why): void {
    const played = playingSince ? Date.now() - playingSince : 0;
    if (played >= STEADY_MS) attempt = 0;
    restarts = played >= STEADY_MS ? 0 : restarts + 1;
    note(played ? `${log || next} (played ${Math.round(played / 1000)} s)` : log || next);
    playingSince = 0;
    const quick = quickReopen(!!playbackStart, next, played);
    const wait = retryDelay(!!playbackStart, next, attempt++);
    const delay = quick ? 0 : wait;
    teardown();
    if (delay === null) {
      reason = why;
      failed = true;
      status = next === 'reconnecting' ? 'offline' : next;
      return;
    }
    status = next;
    check = !quick;
    const gen = generation;
    retryTimer = setTimeout(() => void open(gen), delay);
  }

  function teardown(): void {
    // The last picture of the channel is the one on screen now, not the first.
    // untrack: the effect that (re)opens calls this, and must not rerun when a
    // picture appears.
    untrack(() => {
      if (shown && thumbKey && !playbackStart) saveThumbFromVideo(thumbKey, video);
    });
    shown = false;
    hasSound = false;
    generation++;
    lastBytes = 0;
    kbps = 0;
    clearTimeout(retryTimer);
    player?.stop();
    player = null;
    if (trackId) {
      const id = trackId;
      trackId = null;
      track = null;
      shown = false;
      void core.closeLive(id).catch(() => undefined);
    }
  }

  $effect(() => {
    if (video) video.muted = !sound;
  });

  // (Re)open whenever the channel or stream changes.
  $effect(() => {
    void deviceId;
    void channel;
    void stream;
    void playbackStart;
    void speed;
    void how;
    teardown();
    status = 'connecting';
    untrack(start);
  });

  /** Opens from the beginning, forgetting earlier failures. */
  function start(): void {
    attempt = 0;
    playingSince = 0;
    failed = false;
    h265.clear();
    unconverted.clear();
    told = false;
    fallback = '';
    reason = '';
    check = false;
    again = '';
    void open(generation);
  }

  function retry(e: Event): void {
    e.stopPropagation(); // the tile under the button has its own click
    teardown();
    status = 'connecting';
    start();
  }

  // Closing the window does not unmount components: release the track anyway.
  function onPageHide() {
    teardown();
  }

  onDestroy(() => {
    report = null;
    unsubscribe();
    teardown();
  });
</script>

<svelte:window onpagehide={onPageHide} />

<!-- The <video> only decodes; the picture is drawn into the canvas, which
     always fills its box (see lib/paintVideo.ts). -->
<!-- svelte-ignore a11y_media_has_caption -->
<video bind:this={video} class="app-decoder" muted playsinline autoplay disablepictureinpicture></video>
<canvas class="app-picture" style:opacity={shown || held ? null : 0} use:paintVideo={{ video, fit, aspect, view: zoom?.view }}></canvas>
{#if failed && notice}
  <div data-theme="dark" class="vn-tile__state app-tile__state--off app-tile__state--failed">
    <VideoOff />
    {#if fallback === 'none'}
      <span>{t('This computer cannot play H.265.')}</span>
      <small>{t('Set the video to H.264 in the camera settings.')}</small>
    {:else}
      <span>{t('Could not play this recording.')}</span>
      {#if reason}<small>{reason}</small>{/if}
      <button class="vn-btn vn-btn--sm" onclick={retry} ondblclick={(e) => e.stopPropagation()}><RotateCcw size={14} />{t('Try again')}</button>
    {/if}
  </div>
{/if}
