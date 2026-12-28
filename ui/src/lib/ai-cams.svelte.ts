// Which cameras have AI on, for the Live page: asked for once by the wall and
// shared by its tiles.
import type { AIChannelState, AIStatus, CoreClient } from '../core/index.ts';

export const aiCams = $state<{ status: AIStatus | null }>({ status: null });

/** Follows the AI's state until the returned function is called. */
export function followAI(core: CoreClient): () => void {
  let gone = false;
  core.aiStatus().then((s) => { if (!gone) aiCams.status = s; }, () => {});
  const off = core.onAIStatus((s) => (aiCams.status = s));
  return () => {
    gone = true;
    off();
    aiCams.status = null;
  };
}

/** The camera's AI state, only while AI is on for it. */
export function aiOn(status: AIStatus | null, deviceId: string, channel: number): AIChannelState | undefined {
  return status?.channels.find((c) => c.enabled && c.deviceId === deviceId && c.channel === channel);
}
