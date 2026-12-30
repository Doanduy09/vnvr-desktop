// Sounds made on the spot: no sound file to ship.

let ctx: AudioContext | null = null;
let idle: ReturnType<typeof setTimeout> | undefined;

/** A web view lets sound start on its own only after the user has clicked or typed once. */
function unlock(): void {
  try {
    ctx ??= new AudioContext();
    void ctx.resume().then(rest, () => {});
  } catch {
    // No audio on this computer.
  }
}
/** Lets the sound card sleep again. */
function rest(): void {
  clearTimeout(idle);
  idle = setTimeout(() => void ctx?.suspend().catch(() => {}), 1500);
}
if (typeof AudioContext !== 'undefined') for (const e of ['pointerdown', 'keydown'] as const) globalThis.addEventListener?.(e, unlock, { once: true, capture: true });

/** freq in Hz, from "at" seconds on, dying away over "for" seconds. */
type Note = { freq: number; at: number; for: number; gain: number };

function play(notes: readonly Note[]): void {
  try {
    const c = (ctx ??= new AudioContext());
    void c.resume().then(() => {
      for (const n of notes) {
        const o = c.createOscillator(), g = c.createGain(), t0 = c.currentTime + n.at;
        o.frequency.value = n.freq;
        g.gain.setValueAtTime(0.0001, t0);
        g.gain.exponentialRampToValueAtTime(n.gain, t0 + 0.008);
        g.gain.exponentialRampToValueAtTime(0.0001, t0 + n.for);
        o.connect(g).connect(c.destination);
        o.start(t0);
        o.stop(t0 + n.for + 0.05);
      }
      rest();
    }, () => {});
  } catch {
    // No audio: what it goes with is still on screen.
  }
}

/** Two tones: something urgent, or a match the user is waiting for. */
export function chime(): void {
  play([{ freq: 880, at: 0, for: 0.25, gain: 0.25 }, { freq: 1320, at: 0.18, for: 0.25, gain: 0.25 }]);
}

/** One soft bell, like a new message. */
export function ding(): void {
  // A bell is its note with a quieter, shorter overtone.
  play([{ freq: 1175, at: 0, for: 0.7, gain: 0.16 }, { freq: 2350, at: 0, for: 0.35, gain: 0.05 }, { freq: 3525, at: 0, for: 0.15, gain: 0.02 }]);
}
