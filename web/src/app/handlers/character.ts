// The character: its levels, class, stats and experience.
import { article } from '@/features/shared/words';
import { RequestError } from '@/net/socket';
import type { GameSocket } from '@/net/socket';
import { className } from '@/progression/classes';
import { blockOf, skillById } from '@/progression/skills';
import { autoAssign, hasSplit } from '@/progression/stats';
import { ERR } from '@/protocol/errors';
import type { Data } from '@/protocol/messages';
import { character } from '@/state/character';
import { combatLog } from '@/state/combat-log';
import { settings } from '@/state/settings';
import { skillBar } from '@/state/skill-bar';
import { toasts } from '@/state/toasts';
import { ui } from '@/state/ui';

import type { Ready } from './ready';
import { restoreSkillTimers } from './skills';

/** A promotion gives the key holding another class's block, as the Beginner's Guard, the class's own (blocking.md section 3), saved as any change to the bar is. */
function swapBlock(cls: string): void {
  const own = blockOf(cls);
  const bar = skillBar.getState();
  const key = bar.slots.findIndex((s) => s !== own?.id && skillById(s)?.effect === 'block');
  if (own && key >= 0) {
    bar.put(key, own.id);
  }
}

/** With the setting on, a level-up spends every unspent point by the class's split, as the window's button does; a class with no split spends nothing. */
function autoAssignPoints(socket: GameSocket, d: Data<'levelUp'>): void {
  const c = d.character;
  const unspent = c?.sheet?.points?.unspent ?? 0;
  if (!c || unspent === 0 || !settings.getState().autoAssignPoints || !hasSplit(c.class)) {
    return;
  }
  socket
    .request('spendPoints', { expectedUnspent: unspent, points: autoAssign(c.class, unspent) })
    .catch((err: unknown) => {
      // POINTS_CHANGED: a later level-up's request spends them; without an answer, the badge still shows any left.
      if (
        err instanceof RequestError &&
        !([ERR.POINTS_CHANGED, 'timeout', 'disconnected'] as const).some((c) => c === err.code)
      ) {
        toasts.getState().push(`Could not auto-assign your points: ${err.message}`);
      }
    });
}

export function characterHandlers(socket: GameSocket, ready: Ready): (() => void)[] {
  return [
    socket.on('levelUp', (m) => {
      character.getState().applyLevelUp(m.d);
      combatLog.getState().applyLevelUp(m.d);
      autoAssignPoints(socket, m.d);
      ready.announce();
    }),
    socket.on('promoted', (m) => {
      character.getState().applyPromoted(m.d);
      combatLog.getState().applyPromoted(m.d);
      ui.getState().closeWindow('npc'); // its offer is spent, even if the request's answer was lost
      if (m.d.character) {
        swapBlock(m.d.character.class);
        const name = className(m.d.character.class);
        toasts.getState().push(`You became ${article(name)} ${name}!`, 'info');
      }
    }),
    socket.on('statsChanged', (m) => {
      const before = character.getState().character?.sheet?.skills?.invested;
      character.getState().applyStatsChanged(m.d);
      if (m.d.timers) {
        // into a match and out, and each round's reset: the world's timers replace every one
        restoreSkillTimers(
          m.d.timers.timers,
          character.getState().character?.sheet,
          skillBar.getState().tickMs,
          performance.now(),
        );
      }
      const after = m.d.sheet?.skills?.invested;
      if (before && after) {
        combatLog.getState().applySkillPoints(before, after);
      }
    }),
    socket.on('expGained', (m) => {
      character.getState().applyExpGained(m.d);
      combatLog.getState().applyExpGained(m.d);
    }),
  ];
}
