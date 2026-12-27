// The video reports of the videos on screen, so that the report can be copied
// from the camera's details at any time, not only when the video is stuck.

import type { ChannelKey } from '../wall.ts';

type Report = () => string;

const videos = new Map<ChannelKey, { playback: boolean; report: Report }[]>();

/** Adds a video on screen; the returned function takes it off again. */
export function addReport(key: ChannelKey, playback: boolean, report: Report): () => void {
  const video = { playback, report };
  videos.set(key, [...(videos.get(key) ?? []), video]);
  return () => {
    const left = (videos.get(key) ?? []).filter((v) => v !== video);
    if (left.length) videos.set(key, left);
    else videos.delete(key);
  };
}

/** The report of the camera's video: the recording's where one is replayed; null without a video. */
export function reportOf(key: ChannelKey): string | null {
  const all = videos.get(key);
  return (all?.filter((v) => v.playback).at(-1) ?? all?.at(-1))?.report() ?? null;
}
