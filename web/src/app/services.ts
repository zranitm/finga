import { env } from '@/config/env';
import type { GameView } from '@/game/view';
import { World3DHandle } from '@/game/world3d/handle';
import { createRestClient } from '@/net/rest';
import type { RestClient } from '@/net/rest';
import { GameSocket } from '@/net/socket';
import { binaryCodec, jsonCodec } from '@/protocol/codec';

import { storesHost } from './game-host';

export interface Services {
  readonly rest: RestClient;
  readonly socket: GameSocket;
  readonly game: GameView;
}

/** The socket is on the page's own origin. */
export function socketUrl(pageOrigin: string): string {
  return pageOrigin.replace(/^http/, 'ws') + '/ws';
}

export function createServices(): Services {
  const socket = new GameSocket({
    url: socketUrl(location.origin),
    codec: env.wsJson ? jsonCodec : binaryCodec,
    delayMs: env.netDelayMs,
  });
  return { rest: createRestClient(), socket, game: new World3DHandle(socket, storesHost()) };
}
