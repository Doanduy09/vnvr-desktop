// CPU and memory the app uses, as the shell measures it (src-tauri/src/usage.rs).
import { invoke } from '@tauri-apps/api/core';
import { isTauri } from '../core/tauri.ts';
import { useMock } from '../core/platform.ts';

export interface UsagePart {
  /** Percent of the whole machine, all cores together. */
  cpu: number;
  /** Bytes. */
  memory: number;
}

export interface Usage {
  /** The window and what draws it. */
  app: UsagePart;
  /** vnvr-core. */
  service: UsagePart;
  /** What the service runs: video and AI. */
  helpers: UsagePart;
}

export const usageTotal = (u: Usage): UsagePart => ({
  cpu: u.app.cpu + u.service.cpu + u.helpers.cpu,
  memory: u.app.memory + u.service.memory + u.helpers.memory,
});

export function formatMemory(bytes: number): string {
  const mb = bytes / 1024 / 1024;
  return mb < 1000 ? `${Math.round(mb)} MB` : `${(mb / 1024).toFixed(1)} GB`;
}

export const formatCpu = (percent: number): string => `${percent < 10 ? percent.toFixed(1) : Math.round(percent)}%`;

/** Null where it cannot be measured: a browser on a VNVR Server. */
export async function readUsage(): Promise<Usage | null> {
  if (isTauri()) return invoke<Usage>('app_usage');
  if (!useMock) return null;
  const mb = 1024 * 1024;
  const wobble = () => Math.random();
  return {
    app: { cpu: 6 + wobble() * 2, memory: (420 + wobble() * 10) * mb },
    service: { cpu: 1 + wobble(), memory: (95 + wobble() * 3) * mb },
    helpers: { cpu: 4 + wobble() * 2, memory: (310 + wobble() * 8) * mb },
  };
}
