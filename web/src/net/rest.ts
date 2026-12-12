// The token is read on every call, so a rotation after Hello is picked up at once.
import * as v from 'valibot';

import { env } from '@/config/env';
import { errorText, noAnswerText, refusalCode } from '@/protocol/errors';
import {
  vAccount,
  vArenaBuild,
  vCharacter,
  vCharacters,
  vLeaderboard,
  vPvpProfile,
  vSession,
  vSettings,
  vSkillBar,
  vWardrobe,
} from '@/protocol/gen/rest/valibot.gen';
import type {
  Account,
  ArenaBuild,
  Character,
  Leaderboard,
  PvpProfile,
  Settings,
  Wardrobe,
} from '@/protocol/rest';

import { clearToken, getToken, setToken } from './token';

export class RestError extends Error {
  constructor(
    readonly status: number,
    readonly code: number | 'network' | 'malformed', // the server's refusal code, or why no readable answer came
    message: string,
  ) {
    super(message);
    this.name = 'RestError';
  }
}

export interface RestClient {
  register(username: string, password: string): Promise<Account>;
  login(username: string, password: string): Promise<void>;
  logout(): Promise<void>;
  /** Ends every session of the account; a failure other than 401 keeps the token, as the others may still be open. */
  logoutEverywhere(): Promise<void>;
  listCharacters(): Promise<Character[]>;
  /** Every new character is a Beginner; a class comes later, at a trainer. */
  createCharacter(name: string): Promise<Character>;
  getSettings(): Promise<Settings>;
  putSettings(settings: Settings): Promise<Settings>;
  /** Six skill IDs, '' for an empty key; the server keeps them for the character. */
  putSkillBar(characterId: string, slots: readonly string[]): Promise<{ slots: string[] }>;
  getPvpProfile(characterId: string): Promise<PvpProfile>;
  getWardrobe(): Promise<Wardrobe>;
  /** A match the character is in fights with it from its next round's countdown. */
  putArenaBuild(characterId: string, build: ArenaBuild): Promise<ArenaBuild>;
  getLeaderboard(mode: string): Promise<Leaderboard>;
  /** Calls hear on each answer a rate limit refused, 429, until the returned off. */
  onLimited(hear: () => void): () => void;
}

/** A call that has not answered by then is given up, so a screen waiting on it ends in an error it can show. */
export const REQUEST_TIMEOUT_MS = 10_000;

export function createRestClient(): RestClient {
  const limited = new Set<() => void>();
  /** The answer, as the schema reads it: one that doesn't fit what the contract says is a malformed answer, not data. */
  async function call<S extends v.GenericSchema>(
    schema: S,
    method: string,
    path: string,
    body?: unknown,
    extra?: Pick<RequestInit, 'keepalive'>,
  ): Promise<v.InferOutput<S>> {
    const headers: Record<string, string> = {};
    if (body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    const token = getToken();
    if (token !== null) {
      headers.Authorization = `Bearer ${token}`;
    }
    // The timer covers the body too: an answer that stalls half way is given up like one that never came.
    const abort = new AbortController();
    const timer = setTimeout(() => abort.abort(), REQUEST_TIMEOUT_MS);
    try {
      return await answer(schema, method, path, abort.signal, {
        method,
        headers,
        ...(body !== undefined && { body: JSON.stringify(body) }),
        ...extra,
        signal: abort.signal,
      });
    } finally {
      clearTimeout(timer);
    }
  }

  async function answer<S extends v.GenericSchema>(
    schema: S,
    method: string,
    path: string,
    signal: AbortSignal,
    init: RequestInit,
  ): Promise<v.InferOutput<S>> {
    let res: Response;
    try {
      res = await fetch(env.apiOrigin + path, init);
    } catch (err) {
      console.info(
        `finga: ${method} ${path} reached no server: ${err instanceof Error ? err.message : String(err)}`,
      );
      throw new RestError(0, 'network', noAnswerText.network);
    }
    if (res.status === 429) {
      limited.forEach((hear) => hear());
    }
    if (res.status === 204) {
      return v.parse(schema, undefined);
    }
    let parsed: unknown;
    try {
      parsed = await res.json();
    } catch {
      if (signal.aborted) {
        console.info(`finga: ${method} ${path} stopped answering`);
        throw new RestError(0, 'network', noAnswerText.network);
      }
      console.info(`finga: ${method} ${path} answered ${res.status} with a body that is not JSON`);
      throw new RestError(res.status, 'malformed', noAnswerText.malformed);
    }
    if (!res.ok) {
      throw toRestError(`${method} ${path}`, res.status, parsed);
    }
    const read = v.safeParse(schema, parsed);
    if (!read.success) {
      console.info(
        `finga: ${method} ${path} answered ${res.status} with a body that is not what the contract says: ${read.issues.map((i) => v.getDotPath(i) ?? '(body)').join(', ')}`,
      );
      throw new RestError(res.status, 'malformed', noAnswerText.malformed);
    }
    return read.output;
  }

  return {
    register: (username, password) =>
      call(vAccount, 'POST', '/api/accounts', { username, password }),
    async login(username, password) {
      const { token } = await call(vSession, 'POST', '/api/sessions', {
        username,
        password,
      });
      setToken(token);
    },
    async logout() {
      try {
        await call(v.void(), 'DELETE', '/api/sessions/current');
      } finally {
        clearToken();
      }
    },
    async logoutEverywhere() {
      try {
        await call(v.void(), 'DELETE', '/api/sessions');
      } catch (err) {
        if (err instanceof RestError && err.status === 401) {
          clearToken();
        }
        throw err;
      }
      clearToken();
    },
    listCharacters: async () => (await call(vCharacters, 'GET', '/api/characters')).characters,
    createCharacter: (name) => call(vCharacter, 'POST', '/api/characters', { name }),
    getSettings: async () => settingsOf(await call(vSettings, 'GET', '/api/settings')),
    putSettings: async (settings) =>
      settingsOf(await call(vSettings, 'PUT', '/api/settings', settings)),
    // keepalive: a save made as the tab closes still goes.
    putSkillBar: (characterId, slots) =>
      call(
        vSkillBar,
        'PUT',
        `/api/characters/${encodeURIComponent(characterId)}/skill-bar`,
        { slots },
        { keepalive: true },
      ),
    getPvpProfile: (characterId) =>
      call(vPvpProfile, 'GET', `/api/characters/${encodeURIComponent(characterId)}/pvp`),
    getWardrobe: async () => wardrobeOf(await call(vWardrobe, 'GET', '/api/wardrobe')),
    // keepalive, as the skill bar's
    putArenaBuild: (characterId, build) =>
      call(
        vArenaBuild,
        'PUT',
        `/api/characters/${encodeURIComponent(characterId)}/pvp-build`,
        build,
        { keepalive: true },
      ),
    getLeaderboard: (mode) =>
      call(vLeaderboard, 'GET', `/api/pvp/leaderboard?mode=${encodeURIComponent(mode)}`),
    onLimited: (hear) => {
      limited.add(hear);
      return () => limited.delete(hear);
    },
  };
}

/** The settings the contract answers with, its defaults filled in, and no key left out as undefined. */
function settingsOf(read: v.InferOutput<typeof vSettings>): Settings {
  const { keys, ...flags } = read;
  return keys === undefined ? flags : { ...flags, keys };
}

/** The wardrobe the contract answers with, no piece's item left out as undefined. */
function wardrobeOf(read: v.InferOutput<typeof vWardrobe>): Wardrobe {
  return {
    pieces: read.pieces.map(({ item_id: item, ...piece }) =>
      item === undefined ? piece : { ...piece, item_id: item },
    ),
  };
}

function toRestError(call: string, status: number, body: unknown): RestError {
  if (typeof body === 'object' && body !== null && 'code' in body) {
    const { code } = body;
    if (typeof code === 'number') {
      const refused = refusalCode(code);
      return new RestError(status, refused, errorText(refused));
    }
  }
  console.info(`finga: ${call} answered ${status} without an error body`);
  return new RestError(status, 'malformed', noAnswerText.malformed);
}
