import { readyQuests } from '@/progression/quests';
import { combatLog } from '@/state/combat-log';
import { questPlayer } from '@/state/quests';

/** The quests ready to hand in: one that becomes ready gets a line in the Combat tab. */
export interface Ready {
  /** Tells of each quest ready now that was not before. */
  announce(): void;
  /** Takes what is ready now as already told. */
  seed(): void;
}

export function questsReady(): Ready {
  let told = new Set<string>();
  return {
    announce: () => {
      const now = readyQuests(questPlayer());
      for (const id of now) {
        if (!told.has(id)) {
          combatLog.getState().questReady(id);
        }
      }
      told = new Set(now);
    },
    seed: () => {
      told = new Set(readyQuests(questPlayer()));
    },
  };
}
