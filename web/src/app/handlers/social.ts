// The party, the chat and the trade.
import type { GameSocket } from '@/net/socket';
import { character } from '@/state/character';
import { chat } from '@/state/chat';
import { mapView } from '@/state/map-view';
import { party } from '@/state/party';
import { toasts } from '@/state/toasts';
import { trade } from '@/state/trade';
import { ui } from '@/state/ui';

export function socialHandlers(socket: GameSocket): (() => void)[] {
  return [
    socket.on('partyState', (m) => {
      party.getState().applyPartyState(m.d);
    }),
    socket.on('partyInvited', (m) => {
      party.getState().applyPartyInvited(m.d);
    }),
    socket.on('partySpots', (m) => {
      party.getState().applyPartySpots(m.d);
    }),
    socket.on('chatMessage', (m) => {
      chat.getState().applyChatMessage(m.d, mapView.getState().channel);
    }),
    socket.on('tradeInvited', (m) => {
      trade.getState().applyInvited(m.d);
    }),
    socket.on('tradeState', (m) => {
      // An unopened trade is the inviter's to wait on; the invited answers its invite and sees the trade once it is open.
      const inviter = m.d.sides[0]?.characterId === character.getState().character?.id;
      if (m.d.open || inviter) {
        trade.getState().applyState(m.d);
        ui.getState().openWindow('trade');
      }
    }),
    socket.on('tradeEnded', (m) => {
      const why = trade.getState().applyEnded(m.d);
      if (why !== null) {
        ui.getState().closeWindow('trade');
        toasts.getState().push(why, 'info');
      }
    }),
  ];
}
