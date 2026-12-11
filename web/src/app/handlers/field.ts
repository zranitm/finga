// What the map around the player holds: the field boss, waypoints, the explored cells, the pouches and the teleport channel.
import type { GameSocket } from '@/net/socket';
import { mobName } from '@/progression/names';
import { waypointName } from '@/progression/waypoints';
import { TeleportCancelReason } from '@/protocol/messages';
import { chat } from '@/state/chat';
import { energy } from '@/state/energy';
import { explored } from '@/state/explored';
import { fieldBoss } from '@/state/field-boss';
import { party } from '@/state/party';
import { pouches } from '@/state/pouches';
import { teleport } from '@/state/teleport';
import { toasts } from '@/state/toasts';
import { waypoints } from '@/state/waypoints';

/** Why a teleport ended early, as its notice says it; a death's screen says it already. */
const CANCELLED: Partial<Record<TeleportCancelReason, string>> = {
  [TeleportCancelReason.MOVED]: 'you moved',
  [TeleportCancelReason.ACTED]: 'you attacked',
  [TeleportCancelReason.HIT]: 'you were hit',
};

export function fieldHandlers(socket: GameSocket): (() => void)[] {
  return [
    socket.on('snapshot', (m) => {
      fieldBoss.getState().applySnapshot(m.d.fieldBoss, m.d.fieldBossGone);
      energy.getState().joined();
      pouches.getState().applySnapshot(m.d.pouches);
      party.getState().clearSpots();
    }),
    socket.on('delta', (m) => {
      energy.getState().delta(m.d.ackSeq, m.d.energy);
      pouches.getState().applyDelta(m.d.pouches, m.d.pouchesGone);
    }),
    socket.on('fieldBoss', (m) => {
      fieldBoss.getState().applyFieldBoss(m.d);
      const text = `${mobName(m.d.type)} has appeared!`; // only its map hears it
      toasts.getState().push(text, 'info');
      chat.getState().notice(text);
    }),
    socket.on('fieldBossGone', (m) => {
      fieldBoss.getState().applyGone(m.d);
    }),
    socket.on('areaEntered', (m) => {
      fieldBoss.getState().applySnapshot(m.d.fieldBoss, m.d.fieldBossGone); // a region's area's own, up, beaten, or none in a town
    }),
    socket.on('waypointFound', (m) => {
      waypoints.getState().find(m.d.waypoint);
      toasts.getState().push(`Waypoint found: ${waypointName(m.d.waypoint)}`, 'info'); // the first tick on a new map comes before its view is shown
    }),
    socket.on('explored', (m) => {
      explored.getState().applyExplored(m.d);
    }),
    socket.on('teleportCancelled', (m) => {
      teleport.getState().end();
      const why = CANCELLED[m.d.reason];
      const last = teleport.getState().last;
      if (why) {
        toasts
          .getState()
          .push(
            `${last && 'channel' in last ? 'Channel switch' : 'Teleport'} cancelled: ${why}.`,
            'info',
          );
      }
    }),
  ];
}
