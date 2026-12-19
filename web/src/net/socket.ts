// Knows nothing about stores or the game; app/wiring connects them.
import { create } from '@bufbuild/protobuf';

import { protocolVersion } from '@/gamedata/protocol-version';
import { backoff } from '@/lib/backoff';
import type { BackoffOptions } from '@/lib/backoff';
import { requestId } from '@/lib/id';
import { binaryCodec, ProtocolError } from '@/protocol/codec';
import type { Codec, ServerFrame } from '@/protocol/codec';
import { errorText, noAnswerText, refusalCode } from '@/protocol/errors';
import { ClientMessageSchema, KickReason } from '@/protocol/messages';
import type {
  ClientBodyInit,
  ClientInit,
  ClientMessageType,
  Data,
  MessageType,
} from '@/protocol/messages';
import type { Input } from '@/sim/input';

import { clearToken, getToken, setToken } from './token';

export const PROTOCOL_VERSION = protocolVersion; // the server's protocol.Version, read from its source by scripts/gen-gamedata.ts

export const CLOSE_NO_SUBPROTOCOL = 1008; // the server speaks none of the codecs asked for
export const CLOSE_SLOW_CONSUMER = 4001;
export const CLOSE_NO_PONG = 4002;
export const CLOSE_KICKED = 4003;
export const CLOSE_BAD_MESSAGE = 4004;

/** What a connect still waiting for its Welcome is rejected with when the caller closes the socket: nothing failed, it moved on. */
export class SocketClosedError extends Error {
  constructor() {
    super('connect: the socket was closed');
    this.name = 'SocketClosedError';
  }
}

export type SocketStatus = 'idle' | 'connecting' | 'connected' | 'reconnecting' | 'closed';

/** Why the socket is closed for good. */
export type ClosedReason =
  | 'user'
  | 'kicked' // logged in elsewhere, or abuse
  | 'session_ended' // the token was cleared; log in again
  | 'outdated_protocol' // the page must reload, as for close 1008
  | 'bad_message' // 4004: a client bug a retry would repeat
  | 'no_token';

export interface StatusEvent {
  readonly status: SocketStatus;
  readonly reason?: ClosedReason;
  readonly kick?: KickReason;
  readonly code?: number;
  readonly attempt?: number;
}

export class RequestError extends Error {
  constructor(
    readonly code: number | 'timeout' | 'disconnected', // the server's refusal code, or why no answer came
    message: string,
  ) {
    super(message);
    this.name = 'RequestError';
  }
}

type RequestType =
  | 'inventoryMove'
  | 'inventoryDiscard'
  | 'inventoryDiscardMany'
  | 'equip'
  | 'unequip'
  | 'useItem'
  | 'partyInvite'
  | 'partyRespond'
  | 'partyLeave'
  | 'partyKick'
  | 'partyPromote'
  | 'spendPoints'
  | 'spendSkillPoints'
  | 'chooseTrait'
  | 'useSkill'
  | 'teleport'
  | 'enterPortal'
  | 'switchChannel'
  | 'channels'
  | 'bosses'
  | 'promote'
  | 'resetPoints'
  | 'talk'
  | 'acceptQuest'
  | 'abandonQuest'
  | 'handInQuest'
  | 'pvpQueue'
  | 'pvpLeaveQueue'
  | 'pvpAnswer'
  | 'pvpForfeit'
  | 'takeLoot'
  | 'setLook'
  | 'addToWardrobe'
  | 'shopOpen'
  | 'shopBuy'
  | 'shopSell'
  | 'shopBuyBack'
  | 'marketSearch'
  | 'marketMine'
  | 'marketList'
  | 'marketUnlist'
  | 'marketBuy'
  | 'marketCollect'
  | 'tradeInvite'
  | 'tradeRespond'
  | 'tradeOffer'
  | 'tradeLock'
  | 'tradeConfirm'
  | 'tradeCancel'
  | 'enhance'
  | 'chatSend';
type ActionType = 'attack';

/** A server message as handlers see it: the body's case and value, with the envelope's req and tick. */
export interface Received<T extends MessageType> {
  readonly t: T;
  readonly req: string; // '' unless it answers a request
  readonly tick: number;
  readonly d: Data<T>;
}

/** Who hears a message, in this order: the stores that hold it, the arrival that keeps a scene's messages while it builds, the scene that draws it, then those that read more because of it. */
export const STAGES = ['stores', 'arrival', 'scene', 'watch'] as const;
export type Stage = (typeof STAGES)[number];

export interface SocketOptions {
  readonly url: string;
  /** Binary unless set; the JSON codec is for reading frames in devtools. */
  readonly codec?: Codec;
  /** Development only: a one-way delay on every frame, for latency checks. */
  readonly delayMs?: number;
}

const REQUEST_TIMEOUT_MS = 5000;
const HELLO_TIMEOUT_MS = 4000; // under the server's 5 s window
const PING_INTERVAL_MS = 15_000;
const PONG_TIMEOUT_MS = 5000;
const BACKOFF: BackoffOptions = { baseMs: 500, capMs: 4_000, jitter: 'full' }; // a restarted server is back within a few seconds

interface Pending {
  readonly t: RequestType;
  readonly d: ClientInit<RequestType>;
  readonly resolve: (d: Data<'response'>) => void;
  readonly reject: (err: RequestError) => void;
  readonly seq: number | undefined;
  timer: ReturnType<typeof setTimeout>;
  resent: boolean;
}

type Handler<T extends MessageType> = (msg: Received<T>) => void;

const CONNECTING = 0;
const OPEN = 1;

export class GameSocket {
  private readonly codec: Codec;
  private readonly delayMs: number;

  private ws: WebSocket | null = null;
  private status: SocketStatus = 'idle';
  private characterId: string | null = null;
  private closedByUser = false;
  private reconnecting = false;
  private retryTimer: ReturnType<typeof setTimeout> | null = null;
  private attempt = 0;
  private pendingKick: KickReason | null = null;
  /** Rejects the connect still waiting for its Welcome, which a close would otherwise leave pending. */
  private refuseConnect: ((err: Error) => void) | null = null;

  private seq = 0;
  private lastInputTick: number | null = null;
  private readonly pending = new Map<string, Pending>();
  private readonly handlers = new Map<MessageType, Record<Stage, Set<Handler<MessageType>>>>();
  private readonly statusHandlers = new Set<(e: StatusEvent) => void>();
  private readonly unmatchedHandlers = new Set<(d: Data<'response'>) => void>();

  private pingTimer: ReturnType<typeof setInterval> | null = null;
  private pongDeadline: ReturnType<typeof setTimeout> | null = null;

  rtt: number | null = null;
  /** Server time minus client time. */
  serverTimeOffset: number | null = null;

  constructor(private readonly opts: SocketOptions) {
    this.codec = opts.codec ?? binaryCodec;
    this.delayMs = opts.delayMs ?? 0;
  }

  /** The last Input sequence number sent. */
  get sequence(): number {
    return this.seq;
  }

  /** Resolves on Welcome. */
  connect(characterId: string): Promise<Data<'welcome'>> {
    if (getToken() === null) {
      this.setStatus({ status: 'closed', reason: 'no_token' });
      return Promise.reject(new Error('connect: no session token'));
    }
    this.stopRetry(); // a retry still pending would open a second socket
    this.characterId = characterId;
    this.closedByUser = false;
    this.attempt = 0;
    this.lastInputTick = null;
    return this.open();
  }

  close(): void {
    this.closedByUser = true;
    this.stopRetry();
    this.stopPing();
    const ws = this.ws;
    this.ws = null;
    if (ws?.readyState === OPEN || ws?.readyState === CONNECTING) {
      ws.close(1000, 'bye');
    }
    this.failPending('disconnected', 'the connection was closed');
    this.refuseConnect?.(new SocketClosedError());
    this.refuseConnect = null;
    this.setStatus({ status: 'closed', reason: 'user' });
  }

  on<T extends MessageType>(t: T, handler: Handler<T>, stage: Stage = 'stores'): () => void {
    let stages = this.handlers.get(t);
    if (!stages) {
      stages = { stores: new Set(), arrival: new Set(), scene: new Set(), watch: new Set() };
      this.handlers.set(t, stages);
    }
    const set = stages[stage];
    const h = handler as unknown as Handler<MessageType>; // the set for t only ever sees a t
    set.add(h);
    return () => {
      set.delete(h);
    };
  }

  onStatus(handler: (e: StatusEvent) => void): () => void {
    this.statusHandlers.add(handler);
    return () => {
      this.statusHandlers.delete(handler);
    };
  }

  /** A Response with no req: a refused attack. */
  onUnmatchedResponse(handler: (d: Data<'response'>) => void): () => void {
    this.unmatchedHandlers.add(handler);
    return () => {
      this.unmatchedHandlers.delete(handler);
    };
  }

  /** Sends a tick's keys and view once; a second call for the same tick is refused. */
  sendInput(input: Input, tick: number, view: number): boolean {
    if (!this.isOpen() || tick === this.lastInputTick) {
      return false;
    }
    this.lastInputTick = tick;
    this.seq++;
    this.transmit('input', { ...input, view }, { seq: this.seq });
    return true;
  }

  sendAction<T extends ActionType>(t: T, d: ClientInit<T>): boolean {
    if (!this.isOpen()) {
      return false;
    }
    this.transmit(t, d, { seq: this.seq });
    return true;
  }

  send<T extends 'ping'>(t: T, d: ClientInit<T>): boolean {
    if (!this.isOpen()) {
      return false;
    }
    this.transmit(t, d);
    return true;
  }

  /** Pending across a reconnect, it is re-sent once with a new req and the same payload, keeping its idempotency key; seq, for a press that reads where the player stands (a UseSkill, a Teleport, an EnterPortal, a Talk, a quest, a promotion or a take), is the input it was pressed during. */
  request<T extends RequestType>(t: T, d: ClientInit<T>, seq?: number): Promise<Data<'response'>> {
    return new Promise((resolve, reject) => {
      const req = requestId();
      const pending: Pending = {
        t,
        d,
        resolve,
        reject,
        seq,
        resent: false,
        timer: setTimeout(() => {
          this.pending.delete(req);
          console.info(`finga: ${t} got no response within ${REQUEST_TIMEOUT_MS} ms`);
          reject(new RequestError('timeout', noAnswerText.timeout));
        }, REQUEST_TIMEOUT_MS),
      };
      this.pending.set(req, pending);
      if (this.isOpen()) {
        this.transmit(t, d, { req, ...(seq === undefined ? {} : { seq }) });
      }
    });
  }

  private open(): Promise<Data<'welcome'>> {
    return new Promise((resolve, reject) => {
      const characterId = this.characterId;
      const token = getToken();
      if (characterId === null || token === null) {
        reject(new Error('connect: no character or token'));
        return;
      }
      this.refuseConnect = reject;
      this.setStatus({
        status: this.attempt > 0 ? 'reconnecting' : 'connecting',
        attempt: this.attempt,
      });
      const ws = new WebSocket(this.opts.url, [this.codec.subprotocol]);
      ws.binaryType = 'arraybuffer';
      this.ws = ws;
      this.pendingKick = null;
      let welcomed = false;
      const helloTimer = setTimeout(() => {
        if (!welcomed && this.ws === ws) {
          ws.close(1000, 'no welcome');
        }
      }, HELLO_TIMEOUT_MS);

      ws.onopen = () => {
        if (this.ws === ws) {
          this.transmit('hello', { token, protocolVersion: PROTOCOL_VERSION, characterId }); // transmit sends on this.ws
        }
      };
      const handle = (msg: ServerFrame) => {
        if (this.ws !== ws) {
          return; // delayed frame for a socket already replaced
        }
        if (msg.body.case === 'welcome' && !welcomed) {
          welcomed = true;
          this.refuseConnect = null;
          clearTimeout(helloTimer);
          setToken(msg.body.value.token);
          this.attempt = 0;
          this.reconnecting = false;
          this.setStatus({ status: 'connected' });
          this.startPing();
          this.resendPending();
          this.dispatch(msg);
          resolve(msg.body.value);
          return;
        }
        this.receive(msg);
      };
      ws.onmessage = (event: MessageEvent<unknown>) => {
        const msg = this.decode(event.data);
        if (msg) {
          this.afterDelay(() => handle(msg));
        }
      };
      ws.onclose = (event: CloseEvent) => {
        clearTimeout(helloTimer);
        if (this.ws !== ws) {
          return;
        }
        // For a tester's console: 1006, never clean, is a drop with no close frame, which the server logs as end=dropped.
        console.info(
          `finga: the connection closed with ${event.code}${event.reason ? ` (${event.reason})` : ''}${event.wasClean ? '' : ', not clean'}`,
        );
        this.ws = null;
        this.stopPing();
        const kick = this.pendingKick;
        this.pendingKick = null;
        if (!welcomed) {
          reject(new Error(`connection closed before Welcome (${event.code})`));
        }
        this.afterClose(event.code, kick);
      };
      ws.onerror = () => {
        // onclose follows and decides.
      };
    });
  }

  private afterClose(code: number, kick: KickReason | null): void {
    if (this.closedByUser) {
      return;
    }
    if (code === CLOSE_BAD_MESSAGE) {
      this.failPending('disconnected', 'the server refused a message');
      this.setStatus({ status: 'closed', reason: 'bad_message', code });
      return;
    }
    if (code === CLOSE_NO_SUBPROTOCOL) {
      this.failPending('disconnected', 'the client is outdated');
      this.setStatus({ status: 'closed', reason: 'outdated_protocol', code });
      return;
    }
    if (code === CLOSE_KICKED) {
      switch (kick) {
        case KickReason.SERVER_RESTART:
          this.reconnect();
          return;
        case KickReason.UNAUTHENTICATED:
        case KickReason.SESSION_EXPIRED:
          clearToken();
          this.failPending('disconnected', 'the session ended');
          this.setStatus({ status: 'closed', reason: 'session_ended', kick, code });
          return;
        case KickReason.OUTDATED_PROTOCOL:
          this.failPending('disconnected', 'the client is outdated');
          this.setStatus({ status: 'closed', reason: 'outdated_protocol', kick, code });
          return;
        default: // logged in elsewhere, abuse, no Kicked, or a reason this client does not know
          this.failPending('disconnected', 'kicked');
          this.setStatus({
            status: 'closed',
            reason: 'kicked',
            ...(kick !== null && { kick }),
            code,
          });
          return;
      }
    }
    this.reconnect();
  }

  private reconnect(): void {
    if (this.reconnecting || this.closedByUser) {
      return;
    }
    this.reconnecting = true;
    const delay = backoff(this.attempt, BACKOFF);
    this.attempt++;
    this.setStatus({ status: 'reconnecting', attempt: this.attempt });
    this.retryTimer = setTimeout(() => {
      this.retryTimer = null;
      this.open().catch(() => {
        this.reconnecting = false;
        if (!this.closedByUser && this.status !== 'closed') {
          this.reconnect();
        }
      });
    }, delay);
  }

  private stopRetry(): void {
    if (this.retryTimer !== null) {
      clearTimeout(this.retryTimer);
      this.retryTimer = null;
    }
    this.reconnecting = false;
  }

  private resendPending(): void {
    for (const [req, p] of [...this.pending]) {
      this.pending.delete(req);
      if (p.resent) {
        clearTimeout(p.timer);
        console.info(`finga: ${p.t} lost its answer: the connection dropped twice`);
        p.reject(new RequestError('disconnected', noAnswerText.disconnected));
        continue;
      }
      p.resent = true;
      const again = requestId();
      this.pending.set(again, p);
      this.transmit(p.t, p.d, { req: again, ...(p.seq === undefined ? {} : { seq: p.seq }) });
    }
  }

  private failPending(code: 'disconnected', why: string): void {
    for (const [req, p] of this.pending) {
      clearTimeout(p.timer);
      console.info(`finga: ${p.t} lost its answer: ${why}`);
      p.reject(new RequestError(code, noAnswerText[code]));
      this.pending.delete(req);
    }
  }

  private decode(raw: unknown): ServerFrame | null {
    try {
      if (typeof raw !== 'string' && !(raw instanceof ArrayBuffer)) {
        throw new ProtocolError('frame is neither text nor binary');
      }
      return this.codec.decode(raw);
    } catch (err) {
      console.info(
        `finga: dropped a frame this client cannot read: ${err instanceof ProtocolError ? err.message : String(err)}`,
      );
      return null;
    }
  }

  private receive(msg: ServerFrame): void {
    const { body } = msg;
    switch (body.case) {
      case 'response': {
        const p = this.pending.get(msg.req); // none for an empty req
        const r = body.value;
        if (p) {
          this.pending.delete(msg.req);
          clearTimeout(p.timer);
          if (r.ok) {
            p.resolve(r);
          } else {
            const code = refusalCode(r.code);
            p.reject(new RequestError(code, errorText(code)));
          }
        } else {
          for (const h of this.unmatchedHandlers) {
            h(r);
          }
        }
        break;
      }
      case 'pong': {
        const now = Date.now();
        this.rtt = now - Number(body.value.clientTime);
        this.serverTimeOffset = Number(body.value.serverTime) - (now - this.rtt / 2);
        if (this.pongDeadline) {
          clearTimeout(this.pongDeadline);
          this.pongDeadline = null;
        }
        break;
      }
      case 'kicked':
        this.pendingKick = body.value.reason;
        break;
      default:
        break;
    }
    this.dispatch(msg);
  }

  private dispatch(msg: ServerFrame): void {
    const stages = this.handlers.get(msg.body.case);
    if (stages) {
      const received = { t: msg.body.case, req: msg.req, tick: msg.tick, d: msg.body.value };
      for (const stage of STAGES) {
        for (const h of stages[stage]) {
          try {
            h(received);
          } catch (err) {
            // One handler's bug must not skip the rest, or leave a Welcome's connect pending.
            console.error(`finga: a ${msg.body.case} handler threw`, err);
          }
        }
      }
    }
  }

  private transmit<T extends ClientMessageType>(
    t: T,
    d: ClientInit<T>,
    envelope: { readonly seq?: number; readonly req?: string } = {},
  ): void {
    const ws = this.ws;
    if (ws?.readyState === OPEN) {
      const body = { case: t, value: d } as ClientBodyInit;
      const frame = this.codec.encode(create(ClientMessageSchema, { ...envelope, body }));
      this.afterDelay(() => {
        if (ws.readyState === OPEN) {
          ws.send(frame);
        }
      });
    }
  }

  private afterDelay(fn: () => void): void {
    if (this.delayMs > 0) {
      setTimeout(fn, this.delayMs);
    } else {
      fn();
    }
  }

  /** Whether the socket is connected: a request made now goes out at once, not after a reconnect. */
  isOpen(): boolean {
    return this.status === 'connected' && this.ws !== null && this.ws.readyState === OPEN;
  }

  private setStatus(e: StatusEvent): void {
    this.status = e.status;
    for (const h of this.statusHandlers) {
      h(e);
    }
  }

  private startPing(): void {
    this.stopPing();
    this.pingTimer = setInterval(() => {
      if (!this.isOpen()) {
        return;
      }
      this.send('ping', { clientTime: BigInt(Date.now()) });
      this.pongDeadline ??= setTimeout(() => {
        this.pongDeadline = null;
        // onclose reconnects.
        const ws = this.ws;
        if (ws) {
          ws.close(1000, 'no pong');
        }
      }, PONG_TIMEOUT_MS);
    }, PING_INTERVAL_MS);
  }

  private stopPing(): void {
    if (this.pingTimer) {
      clearInterval(this.pingTimer);
      this.pingTimer = null;
    }
    if (this.pongDeadline) {
      clearTimeout(this.pongDeadline);
      this.pongDeadline = null;
    }
  }
}
