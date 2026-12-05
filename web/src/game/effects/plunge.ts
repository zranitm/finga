// The plunge's look (flight.md section 7): a streak behind the diving body, and on landing a ring of dust spreading over the ground as far as the strike reaches.
import { animate, clamp01, Line, ring } from './draw';
import { burst } from './particles';
import type { Drawn, Stop } from './types';

/** How far the strike reaches, and so how far its ring spreads, metres (actions.yaml's plunge radius). */
export const STRIKE_M = 3;
const STRIKE_MS = 450;
const DUST = 0xd9c7a0;
const DUST_FADE = 0x8a7f70;

/** The ring of dust at the landing spot: a ring spreading to STRIKE_M, fading as it goes, and a puff of dust thrown out along the ground. */
export const plungeStrike: Drawn = (fx, o, now) => {
  const wave = ring(fx, DUST, 0.12, 'over');
  wave.position.set(o.x, o.y + 0.05, o.z);
  const dust: Stop = burst(
    fx,
    { x: o.x, y: o.y + 0.15, z: o.z },
    {
      count: 40,
      color: DUST,
      fade: DUST_FADE,
      size: [0.25, 0.55],
      speed: [2.5, 5.5],
      life: [0.3, 0.7],
      spread: 0.4,
      rise: 0.8,
      blend: 'over',
    },
  );
  return animate(fx, now, now + STRIKE_MS, [wave, { dispose: dust }], (t) => {
    const k = clamp01((t - now) / STRIKE_MS);
    const r = STRIKE_M * (1 - (1 - k) ** 2); // fast out, easing at the edge
    wave.scaling.set(r, 1, r);
    wave.visibility = 1 - k;
  });
};

const STREAK_M = 3; // how far up a diver's streak reaches behind it
const STREAK_COLOR = 0xe8f4ff;
const DIVE_MAX_MS = 4000; // a dive from the ceiling ends in well under this; the world stops the look at the landing
/** The streak's segments from the body up: each thinner and fainter, so it fades toward its top. */
const SEGMENTS = [
  { radius: 0.03, alpha: 0.8 },
  { radius: 0.025, alpha: 0.5 },
  { radius: 0.02, alpha: 0.25 },
] as const;

/** A thin streak straight up from the diving body, fading toward its top, that follows it down. */
export const plungeDive: Drawn = (fx, o, now) => {
  const lines = SEGMENTS.map((s) => new Line(fx, STREAK_COLOR, 2, s.radius));
  return animate(fx, now, now + DIVE_MAX_MS, lines, () => {
    const at = o.follow?.() ?? o;
    lines.forEach((line, i) => {
      const from = at.y + 0.9 + (STREAK_M * i) / SEGMENTS.length;
      const to = at.y + 0.9 + (STREAK_M * (i + 1)) / SEGMENTS.length;
      line.draw(
        [
          { x: at.x, y: from, z: at.z },
          { x: at.x, y: to, z: at.z },
        ],
        SEGMENTS[i]!.alpha,
      );
    });
  });
};
