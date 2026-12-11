// The skill bar’s timers, the arena bar and the fight clock.
import type { GameSocket } from '@/net/socket';
import { skillById, skillCooldownTicks, specAt } from '@/progression/skills';
import { SkillTimerKind } from '@/protocol/messages';
import type { Data } from '@/protocol/messages';
import { character } from '@/state/character';
import { combat } from '@/state/combat';
import { skillBar } from '@/state/skill-bar';
import type { ActiveBuff, Cooldown } from '@/state/skill-bar';

/** The world's skill timers as the skill bar times them, in place of every one it held: each cooldown drains from its full length, with the trait chosen now, at the character's cooldown speed, and ends at its time, as a press's does. */
export function restoreSkillTimers(
  timers: Data<'welcome'>['skillTimers'],
  sheet: Data<'statsChanged'>['sheet'],
  tickMs: number,
  now: number,
): void {
  const cooldowns: Record<string, Cooldown> = {};
  const buffs: ActiveBuff[] = [];
  for (const t of timers) {
    const until = now + Number(t.leftMs);
    if (t.kind === SkillTimerKind.COOLDOWN) {
      const skill = skillById(t.skill);
      const stage =
        skill &&
        specAt(skill, sheet?.skills?.invested[t.skill] ?? 0, sheet?.skills?.traits[t.skill]);
      const full = stage
        ? skillCooldownTicks(stage.cooldown_ms, sheet?.derived?.cooldownSpeed ?? 0, tickMs) * tickMs
        : 0;
      cooldowns[t.skill] = { from: Math.min(now, until - full), until };
    } else if (t.kind === SkillTimerKind.BUFF) {
      buffs.push({ skill: t.skill, points: t.points, trait: t.trait, until });
    }
  }
  skillBar.getState().restoreTimers(cooldowns, buffs, tickMs);
  for (const [skill, c] of Object.entries(cooldowns)) {
    setTimeout(() => {
      if (skillBar.getState().cooldowns[skill] === c) {
        skillBar.getState().cool(skill, null);
      }
    }, c.until - now);
  }
}

export function skillsHandlers(socket: GameSocket): (() => void)[] {
  return [
    socket.on('arenaBar', (m) => {
      skillBar.getState().wear(m.d.skillBar);
    }),
    socket.on('damage', (m) => {
      const me = `p:${character.getState().character?.id ?? ''}`;
      if (m.d.source === me || m.d.target === me) {
        combat.getState().fought();
      }
    }),
  ];
}
