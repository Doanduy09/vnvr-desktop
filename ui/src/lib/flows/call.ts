// The address other systems call to start a scenario.

const CHARS = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789';

/** A key nobody can guess (about 185 bits). */
export function newKey(): string {
  let s = '';
  while (s.length < 32) for (const b of crypto.getRandomValues(new Uint8Array(48))) if (s.length < 32 && (b & 63) < CHARS.length) s += CHARS[b & 63];
  return s;
}

export const callUrl = (secure: boolean, host: string, port: number, key: string) => `${secure ? 'https' : 'http'}://${host}:${port}/hook/${key}`;
