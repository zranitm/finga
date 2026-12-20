import { describe, expect, it } from 'vitest';

import { env, parseEnv } from './env';

describe('env', () => {
  it.each([
    { name: 'unset is no delay', raw: { DEV: true }, want: 0 },
    { name: 'blank is no delay', raw: { VITE_NET_DELAY_MS: ' ', DEV: true }, want: 0 },
    { name: '100 in development', raw: { VITE_NET_DELAY_MS: '100', DEV: true }, want: 100 },
    { name: 'ignored in a build', raw: { VITE_NET_DELAY_MS: '100', DEV: false }, want: 0 },
  ])('$name', ({ raw, want }) => {
    expect(parseEnv(raw).netDelayMs).toBe(want);
  });

  it.each([
    { name: 'not a number', value: 'slow' },
    { name: 'negative', value: '-5' },
    { name: 'fractional', value: '1.5' },
    { name: 'over 5 s', value: '6000' },
  ])('a delay that is $name throws', ({ value }) => {
    expect(() => parseEnv({ VITE_NET_DELAY_MS: value, DEV: true })).toThrow(/VITE_NET_DELAY_MS/);
  });

  it.each([
    { name: 'unset is binary', raw: { DEV: true }, want: false },
    { name: '1 in development', raw: { VITE_WS_JSON: '1', DEV: true }, want: true },
    { name: 'true in development', raw: { VITE_WS_JSON: ' true ', DEV: true }, want: true },
    { name: '0 is binary', raw: { VITE_WS_JSON: '0', DEV: true }, want: false },
    { name: 'false is binary', raw: { VITE_WS_JSON: 'false', DEV: true }, want: false },
    { name: 'ignored in a build', raw: { VITE_WS_JSON: '1', DEV: false }, want: false },
  ])('JSON frames: $name', ({ raw, want }) => {
    expect(parseEnv(raw).wsJson).toBe(want);
  });

  it('a JSON flag that is not 1, true, 0 or false throws', () => {
    expect(() => parseEnv({ VITE_WS_JSON: 'yes', DEV: true })).toThrow(/VITE_WS_JSON/);
  });

  it('the module value comes from import.meta.env', () => {
    expect(typeof env.isDev).toBe('boolean');
    expect(env.netDelayMs).toBe(0);
    expect(env.wsJson).toBe(false);
  });
});
