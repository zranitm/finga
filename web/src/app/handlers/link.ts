// The connection’s state and the refusals no request waited on.
import type { GameSocket, StatusEvent } from '@/net/socket';
import { errorText, refusalCode } from '@/protocol/errors';
import { connection } from '@/state/connection';
import { toasts } from '@/state/toasts';

/** A close that ends the session leaves the world. */
import { leaveWorld } from '../leave';

export function applyStatus(e: StatusEvent): void {
  const c = connection.getState();
  switch (e.status) {
    case 'connecting':
      c.setConnection('connecting');
      return;
    case 'connected':
      c.setConnection('connected');
      return;
    case 'reconnecting':
      c.setConnection('reconnecting', { attempt: e.attempt ?? 0 });
      return;
    case 'closed':
      if (e.reason === 'user' || e.reason === 'no_token') {
        c.setConnection('disconnected');
        return;
      }
      c.setConnection('kicked', e.kick === undefined ? {} : { kick: e.kick });
      leaveWorld();
      if (e.reason === 'outdated_protocol' && typeof location !== 'undefined') {
        location.reload();
      }
      return;
    case 'idle':
      c.setConnection('disconnected');
      return;
  }
}

export function linkHandlers(socket: GameSocket): (() => void)[] {
  return [
    socket.on('pong', () => {
      connection.getState().setRtt(socket.rtt);
    }),
    socket.onStatus(applyStatus),
    socket.onUnmatchedResponse((d) => {
      if (!d.ok) {
        toasts.getState().push(errorText(refusalCode(d.code)));
      }
    }),
  ];
}
