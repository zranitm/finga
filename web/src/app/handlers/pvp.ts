// The PvP queue, its offer and the match.
import { membersNamed } from '@/features/pvp/mates';
import { leaverLine, quitLine } from '@/features/pvp/outcome';
import type { GameSocket } from '@/net/socket';
import { PvpOfferGoneReason, PvpUnqueueReason } from '@/protocol/messages';
import type { Data } from '@/protocol/messages';
import { character } from '@/state/character';
import { chat } from '@/state/chat';
import { awayChanges, pvp, runsOn } from '@/state/pvp';
import { skillBar } from '@/state/skill-bar';
import { toasts } from '@/state/toasts';

/** Why the queue let the player go, as its notice says it: leaving or declining is their own doing, and says nothing; a party member's answer names them; a lapse no one caused is a match that couldn't open. */
function unqueued(d: Data<'pvpUnqueued'>): string | null {
  const me = character.getState().character?.id ?? '';
  const others = d.by.filter((id) => id !== me);
  switch (d.reason) {
    case PvpUnqueueReason.PARTY_CHANGED:
      return 'Your party changed, so it left the queue.';
    case PvpUnqueueReason.LAPSED:
      if (d.by.includes(me)) {
        return 'You didn’t answer the match offer, so you left the queue.';
      }
      return others.length > 0
        ? `${membersNamed(others)} didn’t answer the match offer, so your party left the queue.`
        : 'The match couldn’t open, so you left the queue.';
    case PvpUnqueueReason.DECLINED:
      return others.length > 0
        ? `${membersNamed(others)} declined the match, so your party left the queue.`
        : null;
    default:
      return null;
  }
}

/** The player is out of the match's map, their world bar back: one who left it under way, in a match that runs on, hears at once what it costs them. */
export function leaveMatch(): void {
  skillBar.getState().unwear();
  const mode = pvp.getState().match?.mode ?? '';
  if (pvp.getState().leftMatch()) {
    toasts.getState().push(quitLine(mode), 'info');
  }
}

/** Why a match offer the player accepted fell through. */
const FELL_THROUGH: Partial<Record<PvpOfferGoneReason, string>> = {
  [PvpOfferGoneReason.DECLINED]: 'Someone declined the match.',
  [PvpOfferGoneReason.LAPSED]: 'Someone didn’t answer the match offer.',
};

export function pvpHandlers(socket: GameSocket): (() => void)[] {
  return [
    socket.on('pvpQueued', (m) => {
      pvp.getState().applyQueued(m.d);
    }),
    socket.on('pvpUnqueued', (m) => {
      pvp.getState().applyUnqueued();
      const why = unqueued(m.d);
      if (why) {
        toasts.getState().push(why, 'info');
      }
    }),
    socket.on('pvpOffer', (m) => {
      pvp.getState().applyOffer(m.d);
    }),
    socket.on('pvpOfferGone', (m) => {
      pvp.getState().applyOfferGone(m.d);
      const why = FELL_THROUGH[m.d.reason];
      if (m.d.requeued && why) {
        toasts.getState().push(`${why} You’re back in the queue.`, 'info');
      }
    }),
    socket.on('matchState', (m) => {
      const was = pvp.getState().match;
      pvp.getState().applyMatchState(m.d, m.tick);
      const me = character.getState().character?.id ?? '';
      const { lost, back } = awayChanges(was, pvp.getState().match, me);
      for (const name of lost) {
        toasts.getState().push(`${name} lost connection`, 'info');
      }
      for (const name of back) {
        toasts.getState().push(`${name} is back`, 'info');
      }
    }),
    socket.on('matchEnded', (m) => {
      if (m.d.left && runsOn(m.d.mode)) {
        chat.getState().notice(leaverLine(m.d)); // the card is for those it ended with; a leaver may be anywhere by now
        return;
      }
      pvp.getState().applyMatchEnded(m.d, character.getState().character?.id ?? '');
    }),
  ];
}
