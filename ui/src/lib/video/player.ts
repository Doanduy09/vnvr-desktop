// Players behind VideoSurface. Each one attaches a live stream to a <video>
// element and reports a failure so the surface can reopen with a fresh ticket.

import type { LiveTicket } from '../../core/types.ts';
import type { VideoStep } from './diag.ts';
import { WebRtcPlayer } from './webrtc.ts';
import { MsePlayer } from './mse.ts';
import { JpegPlayer } from './compat.ts';

export interface Player {
  /** Resolves once media is flowing (or at least negotiated). */
  start(): Promise<void>;
  /** Releases every resource. Safe to call twice. */
  stop(): void;
  /** Media bytes received so far, for the bitrate readout (0 if unknown). */
  bytesReceived?(): number;
  /** The state of the picture for the log, when it failed. */
  detail?(): string;
  /** The step the picture is held up at, while there is none. */
  step?(): VideoStep;
  /** The gateway sends H.265, whatever codec is on record for the camera. */
  isHevc?(): boolean;
  /** Seconds the picture runs behind the newest data received. */
  lag?(): number;
  /**
   * When the picture on screen reached this computer (ms since 1970), as the
   * AI's boxes name the picture they were found on; null: not known.
   */
  shownAt?(): number | null;
  /** Called once when the first picture's units are glued together: no graphics chip reads that. */
  onglued?: () => void;
  /** Runs this far behind (ms), so that the AI's boxes are there in time. */
  hold?(ms: number): void;
  /** Whether the negotiated stream has an audio track. */
  hasAudio?(): boolean;
}

export type FailHandler = (reason: string) => void;

export type PlayerKind = 'webrtc' | 'mse';

/**
 * v0.1 plays every codec over MSE/WebSocket. WebRTC in the gateway opens mDNS and
 * wildcard UDP sockets on every interface, which breaks the localhost-only rule.
 * Set to true to play H.264 over WebRTC again (H.265 always stays on MSE).
 */
export const PLAYER_WEBRTC_ENABLED = false;

export function pickPlayer(ticket: Pick<LiveTicket, 'codec'> & { webrtcUrl?: string }, webrtcEnabled = PLAYER_WEBRTC_ENABLED): PlayerKind {
  // A camera of another Hub comes through the local gateway over MSE only (no WebRTC URL).
  if (ticket.webrtcUrl === '') return 'mse';
  return webrtcEnabled && ticket.codec !== 'h265' ? 'webrtc' : 'mse';
}

/** live false: a recording, which may stop by ending. */
export function createPlayer(ticket: LiveTicket, video: HTMLVideoElement, onfail: FailHandler, live = true): Player {
  if (ticket.compat) return new JpegPlayer(ticket.mseUrl, ticket.token, video, onfail);
  return pickPlayer(ticket) === 'webrtc'
    ? new WebRtcPlayer(ticket.webrtcUrl, ticket.token, video, onfail)
    : new MsePlayer(ticket.mseUrl, ticket.token, video, onfail, live);
}
