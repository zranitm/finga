import { afterEach, describe, expect, it, vi } from 'vitest';

import { ERR } from '@/protocol/errors';
import type { PvpProfile } from '@/protocol/rest';
import { restClientOn } from '@/testing/fake-fetch';
import type { FetchLike, HttpResponse } from '@/testing/fake-fetch';

import { REQUEST_TIMEOUT_MS, RestError } from './rest';
import type { RestClient } from './rest';
import { clearToken, getToken, setToken } from './token';

interface Call {
  url: string;
  init: RequestInit;
}

function fakeFetch(reply: (call: Call) => { status: number; body?: unknown } | Error): {
  fetch: FetchLike;
  calls: Call[];
} {
  const calls: Call[] = [];
  const fetch: FetchLike = (url, init) => {
    const call = { url, init };
    calls.push(call);
    const r = reply(call);
    if (r instanceof Error) {
      return Promise.reject(r);
    }
    const res: HttpResponse = {
      status: r.status,
      ok: r.status >= 200 && r.status < 300,
      json: () =>
        r.body === undefined ? Promise.reject(new Error('no body')) : Promise.resolve(r.body),
    };
    return Promise.resolve(res);
  };
  return { fetch, calls };
}

const character = {
  id: '00000000-0000-4000-8000-0000000000c1',
  name: 'Ayla',
  class: 'warrior',
  level: 1,
  exp: 0,
  stats: { str: 12, dex: 5, int: 4, agi: 5, vit: 10 },
  hp: 204,
  map_id: 'town',
  skill_bar: ['', '', '', '', '', '', '', ''],
};

/** What the server answers with for settings: every flag and the zoom, whatever the account set. */
const defaultSettings = {
  auto_assign_points: false,
  chat_pinned: false,
  hide_minimap: false,
  zoom: 0,
  walk: false,
};

const wardrobeBody = {
  pieces: [
    {
      id: 'knight_plate',
      cause: 'item',
      item_id: '00000000-0000-4000-8000-0000000000d1',
      added_at: '2026-11-25T01:00:00Z',
    },
    { id: 'knight_helm', cause: 'rank', added_at: '2026-11-25T02:00:00Z' },
  ],
};
const profile: PvpProfile = {
  standings: [
    {
      mode: 'duel',
      shown: 1640,
      rank: 'gold',
      placement_left: 0,
      wins: 6,
      losses: 2,
      draws: 0,
      place: 12,
    },
  ],
  build: {
    skill_bar: ['strike', 'war_cry', '', '', '', '', '', ''],
    traits: { strike: 'concussion' },
  },
};

describe('rest client', () => {
  afterEach(() => {
    clearToken();
  });

  it.each([
    {
      name: 'register',
      run: (c: RestClient) => c.register('alice', 'correct horse'),
      status: 201,
      body: {
        id: '00000000-0000-4000-8000-0000000000b1',
        username: 'alice',
        created_at: '2026-10-22T00:00:00Z',
      },
      method: 'POST',
      path: '/api/accounts',
      sent: { username: 'alice', password: 'correct horse' },
      want: {
        id: '00000000-0000-4000-8000-0000000000b1',
        username: 'alice',
        created_at: '2026-10-22T00:00:00Z',
      },
    },
    {
      name: 'list characters',
      run: (c: RestClient) => c.listCharacters(),
      status: 200,
      body: { characters: [character] },
      method: 'GET',
      path: '/api/characters',
      sent: undefined,
      want: [character],
    },
    {
      name: 'create a character',
      run: (c: RestClient) => c.createCharacter('Ayla'),
      status: 201,
      body: character,
      method: 'POST',
      path: '/api/characters',
      sent: { name: 'Ayla' },
      want: character,
    },
    {
      name: 'get settings',
      run: (c: RestClient) => c.getSettings(),
      status: 200,
      body: { hide_minimap: true },
      method: 'GET',
      path: '/api/settings',
      sent: undefined,
      want: { ...defaultSettings, hide_minimap: true },
    },
    {
      name: 'put a skill bar',
      run: (c: RestClient) => c.putSkillBar('c 1', ['strike', '', '', '', '', 'spark', '', '']),
      status: 200,
      body: { slots: ['strike', '', '', '', '', 'spark', '', ''] },
      method: 'PUT',
      path: '/api/characters/c%201/skill-bar',
      sent: { slots: ['strike', '', '', '', '', 'spark', '', ''] },
      want: { slots: ['strike', '', '', '', '', 'spark', '', ''] },
    },
    {
      name: 'get a PvP profile',
      run: (c: RestClient) => c.getPvpProfile('c 1'),
      status: 200,
      body: profile,
      method: 'GET',
      path: '/api/characters/c%201/pvp',
      sent: undefined,
      want: profile,
    },
    {
      name: 'get the wardrobe',
      run: (c: RestClient) => c.getWardrobe(),
      status: 200,
      body: wardrobeBody,
      method: 'GET',
      path: '/api/wardrobe',
      sent: undefined,
      want: wardrobeBody,
    },
    {
      name: 'put an arena build',
      run: (c: RestClient) => c.putArenaBuild('c 1', profile.build),
      status: 200,
      body: profile.build,
      method: 'PUT',
      path: '/api/characters/c%201/pvp-build',
      sent: profile.build,
      want: profile.build,
    },
    {
      name: 'get a leaderboard',
      run: (c: RestClient) => c.getLeaderboard('duel'),
      status: 200,
      body: { mode: 'duel', rows: [] },
      method: 'GET',
      path: '/api/pvp/leaderboard?mode=duel',
      sent: undefined,
      want: { mode: 'duel', rows: [] },
    },
    {
      name: 'put settings',
      run: (c: RestClient) => c.putSettings({ chat_pinned: true }),
      status: 200,
      body: { chat_pinned: true },
      method: 'PUT',
      path: '/api/settings',
      sent: { chat_pinned: true },
      want: { ...defaultSettings, chat_pinned: true },
    },
  ])(
    '$name builds the right method, path and body',
    async ({ run, status, body, method, path, sent, want }) => {
      const { fetch, calls } = fakeFetch(() => ({ status, body }));
      const client = restClientOn(fetch);
      await expect(run(client)).resolves.toEqual(want);
      expect(calls).toHaveLength(1);
      expect(calls[0]?.url).toBe(path); // the same origin, as VITE_API_ORIGIN is unset under test
      expect(calls[0]?.init.method).toBe(method);
      const headers = calls[0]?.init.headers as Record<string, string>;
      if (sent === undefined) {
        expect(calls[0]?.init.body).toBeUndefined();
        expect(headers['Content-Type']).toBeUndefined();
      } else {
        expect(JSON.parse(calls[0]?.init.body as string)).toEqual(sent);
        expect(headers['Content-Type']).toBe('application/json');
      }
    },
  );

  it('a skill bar or arena build save asks to outlive the page, so one made as the tab closes still goes', async () => {
    const { fetch, calls } = fakeFetch(({ url }) => ({
      status: 200,
      body: url.endsWith('/skill-bar') ? { slots: profile.build.skill_bar } : profile.build,
    }));
    const client = restClientOn(fetch);
    await client.putSkillBar('c1', []);
    await client.putArenaBuild('c1', profile.build);
    await client.listCharacters().catch(() => undefined);
    expect(calls.map((c) => c.init.keepalive)).toEqual([true, true, undefined]);
  });

  it('login keeps the token, every later call carries it, and logout forgets it', async () => {
    const { fetch, calls } = fakeFetch(({ url }) =>
      url.endsWith('/api/sessions')
        ? { status: 201, body: { token: 'tok-login' } }
        : { status: 204 },
    );
    const client = restClientOn(fetch);
    expect(
      (calls[0]?.init.headers as Record<string, string> | undefined)?.Authorization,
    ).toBeUndefined();
    await client.login('alice', 'correct horse');
    expect(getToken()).toBe('tok-login');
    expect((calls[0]?.init.headers as Record<string, string>).Authorization).toBeUndefined();
    await client.logout();
    expect(calls[1]?.url).toBe('/api/sessions/current');
    expect(calls[1]?.init.method).toBe('DELETE');
    expect((calls[1]?.init.headers as Record<string, string>).Authorization).toBe(
      'Bearer tok-login',
    );
    expect(getToken()).toBeNull();
  });

  it('the next call after a Welcome rotated the token sends the new one', async () => {
    const { fetch, calls } = fakeFetch(() => ({ status: 200, body: { characters: [] } }));
    const client = restClientOn(fetch);
    setToken('tok-login');
    await client.listCharacters();
    setToken('tok-rotated'); // what the socket does on Welcome
    await client.listCharacters();
    expect((calls[0]?.init.headers as Record<string, string>).Authorization).toBe(
      'Bearer tok-login',
    );
    expect((calls[1]?.init.headers as Record<string, string>).Authorization).toBe(
      'Bearer tok-rotated',
    );
  });

  it.each([
    {
      name: 'a 409 on create character keeps its own code, NAME_TAKEN',
      status: 409,
      body: { code: ERR.NAME_TAKEN, message: 'that name is taken' },
      code: ERR.NAME_TAKEN,
      message: 'That name is taken.',
    },
    {
      name: 'a 401 maps to unauthenticated',
      status: 401,
      body: { code: ERR.UNAUTHENTICATED, message: 'invalid credentials or session' },
      code: ERR.UNAUTHENTICATED,
      message: 'Wrong username or password, or your session has ended.',
    },
    {
      name: 'a 429 keeps its own code, LOGIN_RATE_LIMITED',
      status: 429,
      body: { code: ERR.LOGIN_RATE_LIMITED, message: 'too many login attempts' },
      code: ERR.LOGIN_RATE_LIMITED,
      message: 'Too many login attempts. Try again in a minute.',
    },
    {
      name: 'a number this client does not know is kept, and worded with its number',
      status: 500,
      body: { code: 220999, message: 'short and stout' },
      code: 220999,
      message: 'Something went wrong (error 220999).',
    },
    {
      name: 'a code that is not a number is malformed',
      status: 500,
      body: { code: 'teapot', message: 'short and stout' },
      code: 'malformed',
      message: 'The server isn’t answering right now. Try again in a moment.',
    },
    {
      name: 'an error without a code is malformed',
      status: 502,
      body: {},
      code: 'malformed',
      message: 'The server isn’t answering right now. Try again in a moment.',
    },
  ])('$name', async ({ status, body, code, message }) => {
    const { fetch } = fakeFetch(() => ({ status, body }));
    const client = restClientOn(fetch);
    const err = await client.createCharacter('Ayla').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(RestError);
    const re = err as RestError;
    expect(re.status).toBe(status);
    expect(re.code).toBe(code);
    expect(re.message).toMatch(message);
  });

  it('a network failure is a RestError with the network code and no status, its cause in the console', async () => {
    const { fetch } = fakeFetch(() => new Error('connection refused'));
    const client = restClientOn(fetch);
    const err = (await client.getSettings().catch((e: unknown) => e)) as RestError;
    expect(err.code).toBe('network');
    expect(err.status).toBe(0);
    expect(err.message).toBe('Can’t reach the server. Check your connection and try again.');
    expect(console.info).toHaveBeenLastCalledWith(
      'finga: GET /api/settings reached no server: connection refused',
    );
  });

  it('a rate limit’s 429 tells each listener till it’s off, whatever the call, and no other answer does', async () => {
    const { fetch } = fakeFetch((c) =>
      c.url.endsWith('/api/settings')
        ? { status: 429, body: { code: ERR.RATE_LIMITED } }
        : { status: 429 },
    );
    const client = restClientOn(fetch);
    let heard = 0;
    const off = client.onLimited(() => heard++);
    const err = (await client.getSettings().catch((e: unknown) => e)) as RestError;
    expect(err.code).toBe(ERR.RATE_LIMITED);
    await client.getPvpProfile('c1').catch(() => undefined); // a 429 with no body
    expect(heard).toBe(2);
    off();
    await client.getSettings().catch(() => undefined);
    expect(heard).toBe(2);
    const refused = restClientOn(
      fakeFetch(() => ({ status: 409, body: { code: ERR.PVP_NOT_PROMOTED } })).fetch,
    );
    let refusedHeard = 0;
    refused.onLimited(() => refusedHeard++);
    await refused.getPvpProfile('c1').catch(() => undefined);
    expect(refusedHeard).toBe(0);
  });

  it('a body that is not JSON, as a proxy’s page while the server restarts, is malformed', async () => {
    const { fetch } = fakeFetch(() => ({ status: 502 }));
    const client = restClientOn(fetch);
    const err = (await client.getSettings().catch((e: unknown) => e)) as RestError;
    expect([err.status, err.code, err.message]).toEqual([
      502,
      'malformed',
      'The server isn’t answering right now. Try again in a moment.',
    ]);
    expect(console.info).toHaveBeenLastCalledWith(
      'finga: GET /api/settings answered 502 with a body that is not JSON',
    );
  });

  it.each([
    {
      name: 'a field the contract requires left out',
      run: (c: RestClient) => c.createCharacter('Ayla'),
      body: { ...character, skill_bar: undefined },
      issue: 'skill_bar',
    },
    {
      name: 'a field renamed',
      run: (c: RestClient) => c.listCharacters(),
      body: { characters: [{ ...character, mapId: 'town', map_id: undefined }] },
      issue: 'characters.0.map_id',
    },
    {
      name: 'a value outside what the contract allows',
      run: (c: RestClient) => c.getWardrobe(),
      body: { pieces: [{ id: 'x', cause: 'gift', added_at: '2026-11-25T01:00:00Z' }] },
      issue: 'pieces.0.cause',
    },
  ])(
    '$name is a malformed answer, not data the screens would meet',
    async ({ run, body, issue }) => {
      const { fetch } = fakeFetch(() => ({ status: 200, body }));
      const err = (await run(restClientOn(fetch)).catch((e: unknown) => e)) as RestError;
      expect([err.status, err.code]).toEqual([200, 'malformed']);
      expect(console.info).toHaveBeenLastCalledWith(expect.stringContaining(issue));
    },
  );

  it.each([
    { name: 'ends every session and forgets the token', status: 204, rejects: false, kept: null },
    { name: 'forgets a token whose session already ended', status: 401, rejects: true, kept: null },
    {
      name: 'keeps the token when the sessions may still be open',
      status: 500,
      rejects: true,
      kept: 'tok-1',
    },
  ])('logout everywhere $name', async ({ status, rejects, kept }) => {
    const { fetch, calls } = fakeFetch(() =>
      status === 204 ? { status } : { status, body: { code: ERR.INTERNAL, message: 'nope' } },
    );
    const client = restClientOn(fetch);
    setToken('tok-1');
    const done = client.logoutEverywhere();
    if (rejects) {
      await expect(done).rejects.toBeInstanceOf(RestError);
    } else {
      await done;
    }
    expect(calls[0]?.url).toBe('/api/sessions');
    expect(calls[0]?.init.method).toBe('DELETE');
    expect((calls[0]?.init.headers as Record<string, string>).Authorization).toBe('Bearer tok-1');
    expect(getToken()).toBe(kept);
  });

  it('logout forgets the token even when the server call fails', async () => {
    const { fetch } = fakeFetch(() => ({
      status: 401,
      body: { code: ERR.UNAUTHENTICATED, message: 'gone' },
    }));
    const client = restClientOn(fetch);
    setToken('tok-old');
    await expect(client.logout()).rejects.toBeInstanceOf(RestError);
    expect(getToken()).toBeNull();
  });
});

describe('a call that stalls', () => {
  afterEach(() => {
    vi.useRealTimers();
    clearToken();
  });

  const stalled = (reply: (signal: AbortSignal) => Promise<HttpResponse>): FetchLike => {
    return (_url, init) => reply(init.signal!);
  };
  const neverAnswers = (signal: AbortSignal) =>
    new Promise<HttpResponse>((_resolve, reject) => {
      signal.addEventListener('abort', () => reject(new Error('aborted')));
    });

  it('ends as a network RestError after the timeout, which the callers already show', async () => {
    vi.useFakeTimers();
    const client = restClientOn(stalled(neverAnswers));
    const outcome = client.listCharacters().then(
      () => null,
      (err: unknown) => err,
    );
    await vi.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS - 1);
    let settled = false;
    void outcome.then(() => (settled = true));
    await vi.advanceTimersByTimeAsync(0);
    expect(settled).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    const err = await outcome;
    expect(err).toBeInstanceOf(RestError);
    expect(err).toMatchObject({ status: 0, code: 'network' });
  });

  it('is given up too when the answer starts and its body stalls', async () => {
    vi.useFakeTimers();
    const client = restClientOn(
      stalled((signal) =>
        Promise.resolve({
          status: 200,
          ok: true,
          json: () =>
            new Promise<unknown>((_resolve, reject) => {
              signal.addEventListener('abort', () => reject(new Error('aborted')));
            }),
        }),
      ),
    );
    const outcome = client.listCharacters().then(
      () => null,
      (err: unknown) => err,
    );
    await vi.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS);
    expect(await outcome).toMatchObject({ status: 0, code: 'network' });
  });

  it('keeps no timer after an answer', async () => {
    vi.useFakeTimers();
    const client = restClientOn(
      stalled(() =>
        Promise.resolve({ status: 200, ok: true, json: () => Promise.resolve({ characters: [] }) }),
      ),
    );
    await client.listCharacters();
    expect(vi.getTimerCount()).toBe(0);
  });
});
