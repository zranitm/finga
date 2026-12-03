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
    wallet.getState().applyWelcome(create(WelcomeSchema, { gold: 1200n, goldRevision: 1n }));
    expect(wallet.getState().gold).toBe(1200n);
    wallet
      .getState()
      .applyWalletChanged(
        create(WalletChangedSchema, { gold: 1214n, delta: 14n, cause: 'drop', revision: 2n }),
      );
    expect(wallet.getState().gold).toBe(1214n);
    wallet.getState().clear();
    expect(wallet.getState().gold).toBe(0n);
  });

  it('a new character’s Welcome at revision 0 takes its first change', () => {
    wallet.getState().applyWelcome(create(WelcomeSchema, { gold: 0n, goldRevision: 0n }));
    wallet
      .getState()
      .applyWalletChanged(
        create(WalletChangedSchema, { gold: 2n, delta: 2n, cause: 'drop', revision: 1n }),
      );
    expect([wallet.getState().gold, wallet.getState().revision]).toEqual([2n, 1n]);
  });

  it('keeps the newest balance when changes arrive out of order, by revision', () => {
    wallet.getState().applyWelcome(create(WelcomeSchema, { gold: 100n, goldRevision: 10n }));
    const change = (gold: bigint, revision: bigint) =>
      wallet
        .getState()
        .applyWalletChanged(
          create(WalletChangedSchema, { gold, delta: 1n, cause: 'drop', revision }),
        );
    change(150n, 12n);
    change(130n, 11n); // the older, arriving late
    expect([wallet.getState().gold, wallet.getState().revision]).toEqual([150n, 12n]);
    change(90n, 9n); // older than the Welcome's own
    expect(wallet.getState().gold).toBe(150n);
    change(200n, 13n);
    expect(wallet.getState().gold).toBe(200n);
    change(777n, 13n); // a repeat of the newest
    expect(wallet.getState().gold).toBe(200n);
    wallet.getState().clear();
    expect([wallet.getState().gold, wallet.getState().revision]).toEqual([0n, 0n]);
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
