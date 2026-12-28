// Settings > Storage: names of the picture kinds and the sums the page and its
// dialog show.

import type { PictureKind, PictureUsage, StorageInfo, StorageTotal } from '../core/types.ts';
import { t } from './i18n.svelte.ts';
import { bytesText } from './cloud.ts';

export const NONE: StorageTotal = { count: 0, bytes: 0 };

export function sum(list: readonly StorageTotal[]): StorageTotal {
  return list.reduce((a, b) => ({ count: a.count + b.count, bytes: a.bytes + b.bytes }), NONE);
}

export function pictureKindLabel(k: PictureKind): string {
  switch (k) {
    case 'events':
      return t('Event pictures');
    case 'objects':
      return t('People and vehicles going past');
    case 'plates':
      return t('Licence plates and their vehicles');
    case 'violations':
      return t('Rule violations');
    case 'scan':
      return t('Found by searching recordings');
    default:
      return t('Recognised people');
  }
}

/** "1,234 pictures · 3.2 GB". */
export function amount(n: StorageTotal): string {
  return n.count ? `${t('{count, plural, one {# picture} other {# pictures}}', { count: n.count })} · ${bytesText(n.bytes)}` : t('No pictures');
}

/** What clearing these kinds deletes: every picture (days 0), or those older than days. */
export function toClear(list: readonly PictureUsage[], kinds: readonly PictureKind[], days: number): StorageTotal {
  return sum(list.filter((u) => kinds.includes(u.kind)).map((u) => u.ages.find((a) => a.days === days) ?? NONE));
}

/** The moment to clear up to, so that exactly what was measured goes: what came after it stays. */
export function clearBefore(info: StorageInfo, days: number): string {
  return new Date(Date.parse(info.measuredAt!) - days * 864e5).toISOString();
}

export interface DiskPart {
  id: 'pictures' | 'recordings' | 'saved' | 'other';
  bytes: number;
  /** Percent of the disk. */
  share: number;
}

/**
 * The bars: the disk with the pictures, and the recordings' own disk when it
 * is another one. "Other" is what the disk holds besides VNVR's files.
 */
export function diskParts(info: StorageInfo): { main: DiskPart[]; recording?: DiskPart[] } {
  const pictures = sum(info.pictures).bytes;
  const recordings = sum(info.recordings).bytes;
  const part = (disk: { free: number; total: number }, own: [DiskPart['id'], number][]): DiskPart[] => {
    const known = own.reduce((n, [, b]) => n + b, 0);
    const all: [DiskPart['id'], number][] = [...own, ['other', Math.max(0, disk.total - disk.free - known)]];
    return all.map(([id, bytes]) => ({ id, bytes, share: disk.total ? Math.min(100, (bytes / disk.total) * 100) : 0 }));
  };
  if (info.recordingDisk) return { main: part(info.disk, [['pictures', pictures], ['saved', info.saved.bytes]]), recording: part(info.recordingDisk, [['recordings', recordings]]) };
  return { main: part(info.disk, [['pictures', pictures], ['recordings', recordings], ['saved', info.saved.bytes]]) };
}
