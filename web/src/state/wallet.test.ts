import { create } from '@bufbuild/protobuf';
import { beforeEach, describe, expect, it } from 'vitest';

import { WalletChangedSchema, WelcomeSchema } from '@/protocol/messages';

import { combatLog } from './combat-log';
import { goldText, wallet } from './wallet';

describe('wallet', () => {
  beforeEach(() => {
    wallet.reset();
    combatLog.reset();
  });

  it('takes its balance from the Welcome, then from each change, which says the balance after', () => {
    wallet.getState().applyWelcome(create(WelcomeSchema, { gold: 1200n }));
    expect(wallet.getState().gold).toBe(1200n);
    wallet
      .getState()
      .applyWalletChanged(create(WalletChangedSchema, { gold: 1214n, delta: 14n, cause: 'drop' }));
    expect(wallet.getState().gold).toBe(1214n);
    wallet.getState().clear();
    expect(wallet.getState().gold).toBe(0n);
  });

  it('writes gold in whole coins with thousands apart', () => {
    expect(goldText(0n)).toBe('0');
    expect(goldText(1234567n)).toBe('1,234,567');
  });

  it('a change adds a line to the Combat tab, gained or spent, and one of nothing none', () => {
    const s = combatLog.getState();
    s.applyWalletChanged(create(WalletChangedSchema, { gold: 14n, delta: 14n, cause: 'drop' }));
    s.applyWalletChanged(create(WalletChangedSchema, { gold: 14n, delta: 0n, cause: 'drop' }));
    s.applyWalletChanged(create(WalletChangedSchema, { gold: 0n, delta: -14n, cause: 'reset' }));
    expect(combatLog.getState().lines).toMatchObject([
      { kind: 'gold', delta: 14, cause: 'drop' },
      { kind: 'gold', delta: -14, cause: 'reset' },
    ]);
  });
});
