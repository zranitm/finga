import { useEffect, useState } from 'react';

import { Button } from '@/components/Button';
import { problemOf } from '@/features/shared/problem';
import type { GameSocket } from '@/net/socket';
import { party } from '@/state/party';
import type { Invite } from '@/state/party';
import { toasts } from '@/state/toasts';

export const INVITE_SECONDS = 30;

export interface InviteToastProps {
  readonly socket: Pick<GameSocket, 'request'>;
}

export function InviteToasts({ socket }: InviteToastProps) {
  const invites = party.use((s) => s.invites);
  if (invites.length === 0) {
    return null;
  }
  return (
    <div className="invites">
      {invites.map((inv) => (
        <InviteItem key={inv.inviteId} invite={inv} socket={socket} />
      ))}
    </div>
  );
}

function InviteItem({
  invite,
  socket,
}: {
  readonly invite: Invite;
  readonly socket: Pick<GameSocket, 'request'>;
}) {
  const [left, setLeft] = useState(() => secondsLeft(invite, Date.now()));
  useEffect(() => {
    const id = setInterval(() => {
      const s = secondsLeft(invite, Date.now());
      setLeft(s);
      if (s <= 0) {
        party.getState().dismissInvite(invite.inviteId);
      }
    }, 1000);
    return () => clearInterval(id);
  }, [invite]);

  const respond = (accept: boolean) => {
    party.getState().dismissInvite(invite.inviteId);
    void socket
      .request('partyRespond', { inviteId: invite.inviteId, accept })
      .catch((err: unknown) => {
        if (accept) {
          toasts.getState().push(problemOf(err)); // a refused accept says why, as an invite that expired or a full party
        }
      });
  };

  return (
    <div className="invite" role="status">
      <span>
        <strong>{invite.fromName}</strong> invites you to a party ({left}s)
      </span>
      <Button onClick={() => respond(true)}>Accept</Button>
      <Button variant="quiet" onClick={() => respond(false)}>
        Decline
      </Button>
    </div>
  );
}

function secondsLeft(invite: Invite, nowMs: number): number {
  return Math.max(0, Math.ceil((invite.at + INVITE_SECONDS * 1000 - nowMs) / 1000));
}
