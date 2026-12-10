import { useEffect, useState } from 'react';

import { Button } from '@/components/Button';
import { problemOf } from '@/features/shared/problem';
import { economy } from '@/gamedata/economy';
import type { GameSocket } from '@/net/socket';
import { toasts } from '@/state/toasts';
import { trade } from '@/state/trade';
import type { TradeInvite } from '@/state/trade';

export interface TradeInviteToastProps {
  readonly socket: Pick<GameSocket, 'request'>;
}

/** A trade's invite with the seconds it has left; the world ends it unanswered at its own tick, this only stops showing it. */
export function TradeInviteToast({ socket }: TradeInviteToastProps) {
  const invite = trade.use((s) => s.invite);
  if (!invite) {
    return null;
  }
  return <Invite key={invite.tradeId} invite={invite} socket={socket} />;
}

function Invite({
  invite,
  socket,
}: {
  readonly invite: TradeInvite;
  readonly socket: Pick<GameSocket, 'request'>;
}) {
  const [left, setLeft] = useState(() => secondsLeft(invite));
  useEffect(() => {
    const id = setInterval(() => {
      const s = secondsLeft(invite);
      setLeft(s);
      if (s <= 0) {
        clearInterval(id); // hidden, not dropped: the world's TradeEnded still finds the invite and says it ran out
      }
    }, 1000);
    return () => clearInterval(id);
  }, [invite]);
  const respond = (accept: boolean) => {
    if (!accept) {
      trade.getState().dismissInvite();
    }
    void socket
      .request('tradeRespond', { tradeId: invite.tradeId, accept })
      .catch((err: unknown) => {
        if (accept) {
          toasts.getState().push(problemOf(err)); // a refused accept says why, as a lapsed or busy trade
        }
      });
  };
  if (left <= 0) {
    return null;
  }
  return (
    <div className="invites">
      <div className="invite" role="status">
        <span>
          <strong>{invite.fromName}</strong> invites you to trade ({left}s)
        </span>
        <Button onClick={() => respond(true)}>Accept</Button>
        <Button variant="quiet" onClick={() => respond(false)}>
          Decline
        </Button>
      </div>
    </div>
  );
}

function secondsLeft(invite: TradeInvite): number {
  return Math.max(0, Math.ceil((invite.at + economy.trade_invite_ms - Date.now()) / 1000));
}
