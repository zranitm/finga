// A join and a change of map: what ends with the old map, and what the new one starts.
import { missedLines } from '@/features/pvp/outcome';
import type { GameSocket } from '@/net/socket';
import { isMatchMap } from '@/progression/names';
import { character } from '@/state/character';
import { chat } from '@/state/chat';
import { energy } from '@/state/energy';
import { forge } from '@/state/forge';
import { inventory } from '@/state/inventory';
import { party } from '@/state/party';
import { pvp } from '@/state/pvp';
import { quests } from '@/state/quests';
import { resetScope } from '@/state/store';
import { mapWindows, ui } from '@/state/ui';
import { wallet } from '@/state/wallet';
import { waypoints } from '@/state/waypoints';

import { leaveMatch } from './pvp';
import type { Ready } from './ready';
import { restoreSkillTimers } from './skills';

/** What is tied to the map the player is on ends with it, on a join and on a map change. */
function endMap(): void {
  for (const w of mapWindows) {
    ui.getState().closeWindow(w);
  }
  resetScope('map');
  forge.getState().close(); // the warning's tick lasts until the world is left
}

export function joinHandlers(socket: GameSocket, ready: Ready): (() => void)[] {
  return [
    socket.on('welcome', (m) => {
      character.getState().applyWelcome(m.d);
      energy.getState().welcome(m.d.character?.energy ?? 0);
      inventory.getState().applyWelcome(m.d);
      wallet.getState().applyWelcome(m.d);
      quests.getState().applyWelcome(m.d);
      waypoints.getState().applyWelcome(m.d.waypoints);
      endMap(); // a join starts out of combat and with no channel: a drop took them with the player
      pvp.getState().applyUnqueued(); // the queue sends its ticket again
      for (const line of missedLines(m.d)) {
        chat.getState().notice(line);
      }
      if (!isMatchMap(m.d.mapId)) {
        leaveMatch(); // a join lands in a match only on a place held through a drop (pvp.md section 4)
      }
      restoreSkillTimers(
        m.d.skillTimers,
        m.d.character?.sheet,
        1000 / (m.d.tickRateHz || 20),
        performance.now(),
      ); // a Welcome is a fresh join, which counts on the world's from its last checkpoint
      if (m.d.token === '') {
        // A rejoin the server made, with no token: play went on, so a quest ready since gets its line, and the party stays until the PartyState right behind.
        ready.announce();
      } else {
        party.getState().applyWelcome();
        ready.seed();
      }
    }),
    socket.on('mapChange', (m) => {
      endMap(); // the bar and the glow, a shop, a broker, a forge and a trade are the old map's
      if (!isMatchMap(m.d.mapId)) {
        leaveMatch();
      }
    }),
  ];
}
