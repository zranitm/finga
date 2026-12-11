// Where the server's messages meet the stores: each feature's handlers, composed here.
import type { GameSocket } from '@/net/socket';

import { characterHandlers } from './handlers/character';
import { fieldHandlers } from './handlers/field';
import { itemsHandlers } from './handlers/items';
import { joinHandlers } from './handlers/join';
import { linkHandlers } from './handlers/link';
import { pvpHandlers } from './handlers/pvp';
import { questsHandlers } from './handlers/quests';
import { questsReady } from './handlers/ready';
import { skillsHandlers } from './handlers/skills';
import { socialHandlers } from './handlers/social';

export { applyStatus } from './handlers/link';
export { leaveCharacter, leaveWorld } from './leave';

export function wireSocket(socket: GameSocket): () => void {
  const ready = questsReady();
  const offs = [
    ...joinHandlers(socket, ready),
    ...fieldHandlers(socket),
    ...characterHandlers(socket, ready),
    ...questsHandlers(socket, ready),
    ...itemsHandlers(socket),
    ...socialHandlers(socket),
    ...pvpHandlers(socket),
    ...skillsHandlers(socket),
    ...linkHandlers(socket),
  ];
  return () => {
    for (const off of offs) {
      off();
    }
  };
}
