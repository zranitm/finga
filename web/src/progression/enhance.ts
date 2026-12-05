// Weapon enhancement's rules as the client counts them for the forge window (enhancement.md section 2), from the same tables the server loads: what a try costs, its chances, and the attack a level adds. The server decides every try; these numbers only tell the player what to expect.
import { enhance } from '@/gamedata/enhance';

export const MAX_ENHANCEMENT = 15;

/** The try that takes a weapon of weaponLevel from level `from` to the next. */
export interface Try {
  /** The level tried for. */
  readonly to: number;
  readonly gold: number;
  /** The whetstone item and how many. */
  readonly stone: string;
  readonly stones: number;
  /** Whether a spirit essence is taken too, and which. */
  readonly essence: string | null;
  /** Percent chance of success. */
  readonly success: number;
  /** Percent chance a failure breaks the weapon; 0 below +11. */
  readonly breakChance: number;
}

/** The try from level `from`, or null at +15 (or beyond), or for a level no whetstone grade takes. */
export function tryFor(weaponLevel: number, from: number): Try | null {
  if (from < 0 || from >= MAX_ENHANCEMENT) {
    return null;
  }
  const to = from + 1;
  const level = enhance.levels[to - 1]!;
  const grade = enhance.grades.find((g) => weaponLevel >= g.from && weaponLevel <= g.to);
  if (!grade) {
    return null;
  }
  return {
    to,
    gold: weaponLevel * enhance.gold_rate * to,
    stone: grade.item,
    stones: level.stones,
    essence: to >= enhance.essence.from ? enhance.essence.item : null,
    success: level.success,
    breakChance: level.break,
  };
}

/** The chance a try breaks the weapon, percent: the failures that break, over the whole try. 22.5 at +15. */
export function breakOfTry(t: Try): number {
  return ((100 - t.success) * t.breakChance) / 100;
}

/** The attack a weapon at `level` adds to the attack it rolled, its share of it rounded down. As the server's. */
export function bonus(rolled: number, level: number): number {
  let percent = 0;
  for (let i = 0; i < Math.min(Math.max(level, 0), MAX_ENHANCEMENT); i++) {
    percent += enhance.levels[i]!.share;
  }
  return Math.floor((rolled * percent) / 100);
}
