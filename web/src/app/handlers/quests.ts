// The quest dialog and the log, and the quests ready to hand in.
import type { GameSocket } from '@/net/socket';
import { combatLog } from '@/state/combat-log';
import { inventory } from '@/state/inventory';
import { outdates, quests } from '@/state/quests';
import { ui } from '@/state/ui';

import type { Ready } from './ready';

export function questsHandlers(socket: GameSocket, ready: Ready): (() => void)[] {
  return [
    socket.on('npcDialog', (m) => {
      quests.getState().applyNpcDialog(m.d);
      ui.getState().openWindow('npc');
    }),
    socket.on('questChanged', (m) => {
      if (outdates(quests.getState().dialog, m.d)) {
        ui.getState().closeWindow('npc');
      }
      quests.getState().applyQuestChanged(m.d);
      combatLog.getState().applyQuestChanged(m.d);
      ready.announce();
    }),
    socket.on('inventoryChanged', (m) => {
      inventory.getState().applyInventoryChanged(m.d);
      ready.announce();
    }),
  ];
}
