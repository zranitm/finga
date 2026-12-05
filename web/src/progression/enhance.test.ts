import { describe, expect, it } from 'vitest';

import { bonus, breakOfTry, tryFor } from './enhance';

// enhancement.md section 2's tables and examples, as the server's own tests hold them.
describe('weapon enhancement', () => {
  it('a try costs the weapon’s level times 20 times the level tried for, in the weapon’s whetstone', () => {
    expect(tryFor(1, 0)).toMatchObject({
      to: 1,
      gold: 20,
      stone: 'rough_whetstone',
      stones: 1,
      essence: null,
    });
    expect(tryFor(30, 14)).toMatchObject({
      to: 15,
      gold: 9000,
      stone: 'starsteel_whetstone',
      stones: 5,
      essence: 'spirit_essence',
    });
    expect(tryFor(13, 3)).toMatchObject({ gold: 13 * 20 * 4, stone: 'rough_whetstone', stones: 2 });
    expect(tryFor(14, 9)).toMatchObject({
      gold: 14 * 20 * 10,
      stone: 'fine_whetstone',
      stones: 4,
      essence: null,
    });
    expect(tryFor(21, 10)).toMatchObject({ stone: 'fine_whetstone', essence: 'spirit_essence' });
    expect(tryFor(22, 6)).toMatchObject({ stone: 'starsteel_whetstone', stones: 3 });
  });

  it('there is no try from +15, below +0 or for a level no grade takes', () => {
    expect(tryFor(10, 15)).toBeNull();
    expect(tryFor(10, -1)).toBeNull();
    expect(tryFor(31, 0)).toBeNull();
  });

  it('the chances fall from a sure +1 to 10% at +15, and a failure can break the weapon from +11', () => {
    const success = [100, 95, 90, 85, 80, 70, 60, 50, 45, 40, 30, 25, 20, 15, 10];
    const broke = [0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 10, 15, 20, 25];
    success.forEach((s, i) => {
      expect(tryFor(1, i)).toMatchObject({ success: s, breakChance: broke[i] });
    });
  });

  it('the chance of breaking on the whole try is the failures that break: 22.5% at +15', () => {
    expect(breakOfTry(tryFor(1, 14)!)).toBe(22.5);
    expect(breakOfTry(tryFor(1, 10)!)).toBe(3.5);
    expect(breakOfTry(tryFor(1, 5)!)).toBe(0);
  });

  it('a level adds its band’s shares of the rolled attack, rounded down', () => {
    const adds: Record<number, number> = { 1: 3, 5: 15, 6: 19, 10: 35, 11: 41, 15: 65 };
    for (const [level, want] of Object.entries(adds)) {
      expect(bonus(100, Number(level))).toBe(want);
    }
    expect(bonus(17, 3)).toBe(1);
    expect(bonus(50, 0)).toBe(0);
  });
});
