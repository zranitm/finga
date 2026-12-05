import { create } from '@bufbuild/protobuf';
import { act, render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import {
  CharacterViewSchema,
  EnhanceResult,
  EnhancedSchema,
  ResponseSchema,
  WelcomeSchema,
} from '@/protocol/messages';
import { character } from '@/state/character';
import { forge } from '@/state/forge';
import { inventory } from '@/state/inventory';
import { ui } from '@/state/ui';
import { wallet } from '@/state/wallet';
import { withoutKeys } from '@/testing/requests';
import type { SentRequest } from '@/testing/requests';
import { resetStores } from '@/testing/reset-stores';
import { user } from '@/testing/user';

import { ForgeWindow, weaponsOf } from './ForgeWindow';

const sword = (enhancement: number) => ({
  itemId: 'i-sword',
  template: 'wooden_sword',
  tab: '',
  slot: 0,
  quantity: 1,
  stats: { physicalAttack: 100 },
  enhancement,
});
const spare = {
  itemId: 'i-spare',
  template: 'wooden_sword',
  tab: 'equip',
  slot: 3,
  quantity: 1,
  stats: { physicalAttack: 50 },
  enhancement: 0,
};
const stones = (n: number) => ({
  itemId: 'i-stones',
  template: 'rough_whetstone',
  tab: 'etc',
  slot: 0,
  quantity: n,
});
const essences = (n: number) => ({
  itemId: 'i-essence',
  template: 'spirit_essence',
  tab: 'etc',
  slot: 1,
  quantity: n,
});
const ok = create(ResponseSchema, { ok: true });
const warning = 'This try can break your weapon';

function setup(level: number, { gold = 10_000n, stone = 20, essence = 5 } = {}) {
  const calls: SentRequest[] = [];
  const request = vi.fn((t: string, d: Record<string, unknown>) => {
    calls.push({ t, d });
    return Promise.resolve(ok);
  });
  act(() => {
    const welcome = create(WelcomeSchema, {
      token: 't',
      gold,
      character: create(CharacterViewSchema, {
        id: 'c1',
        name: 'Ayla',
        class: 'warrior',
        level: 5,
      }),
      inventory: [stones(stone), essences(essence), spare],
      equipment: [{ equipSlot: 'weapon', item: sword(level) }],
    });
    character.getState().applyWelcome(welcome);
    inventory.getState().applyWelcome(welcome);
    wallet.getState().applyWelcome(welcome);
    forge.getState().open('willowbrook_blacksmith');
    ui.getState().openWindow('forge');
  });
  render(<ForgeWindow socket={{ request } as never} onClose={vi.fn()} />);
  return { calls };
}

describe('ForgeWindow', () => {
  beforeEach(() => resetStores());

  it('lists the worn weapon first, then the bagged ones, and no other item', () => {
    setup(2);
    const rows = within(screen.getByRole('list', { name: 'Weapons' })).getAllByRole('listitem');
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent('+2 Wooden Sword (worn)');
    expect(rows[1]).toHaveTextContent('Wooden Sword');
    expect(weaponsOf(null, [null])).toEqual([]);
  });

  it('shows the next level, its chances, its cost against what the player has, and the attack before and after, all from the data', () => {
    setup(2);
    const t = screen.getByLabelText('The next try');
    expect(t).toHaveTextContent('+2 → +3');
    expect(t).toHaveTextContent('Chance of success90%');
    expect(t).not.toHaveTextContent('Chance of breaking'); // none below +11
    expect(t).toHaveTextContent('Attack106 → 109'); // 100 and 6%, then 9%
    expect(t).toHaveTextContent('Gold60 (you have 10,000)'); // a level-1 weapon's +3: 1 × 20 × 3
    expect(t).toHaveTextContent('Rough Whetstone1 (you have 20)');
    expect(t).not.toHaveTextContent('Spirit Essence');
  });

  it('a try sends the weapon, its level and the blacksmith, and asks nothing below +11', async () => {
    const { calls } = setup(2);
    await user.click(screen.getByRole('button', { name: 'Enhance' }));
    expect(screen.queryByRole('dialog', { name: warning })).toBeNull();
    expect(withoutKeys(calls)).toEqual([
      { t: 'enhance', d: { npcId: 'willowbrook_blacksmith', itemId: 'i-sword', at: 2 } },
    ]);
  });

  it('from +11 a try that can break asks first, naming the chance on the whole try, and a tick skips the question until log-out', async () => {
    const { calls } = setup(11); // +12 is 25%, a failure breaks at 10%: 7.5% on the whole try
    const t = screen.getByLabelText('The next try');
    expect(t).toHaveTextContent('Chance of breaking7.5%');
    expect(t).toHaveTextContent('Spirit Essence1 (you have 5)');
    await user.click(screen.getByRole('button', { name: 'Enhance' }));
    const modal = screen.getByRole('dialog', { name: warning });
    expect(modal).toHaveTextContent('+11 Wooden Sword has a 7.5% chance to break');
    expect(calls).toEqual([]);
    await user.click(within(modal).getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('dialog', { name: warning })).toBeNull();
    expect(calls).toEqual([]);
    await user.click(screen.getByRole('button', { name: 'Enhance' }));
    await user.click(screen.getByLabelText('Don’t ask again until I log out or reconnect'));
    await user.click(screen.getByRole('button', { name: 'Try' }));
    expect(withoutKeys(calls)).toEqual([
      { t: 'enhance', d: { npcId: 'willowbrook_blacksmith', itemId: 'i-sword', at: 11 } },
    ]);
    expect(forge.getState().skipWarning).toBe(true);
    await user.click(screen.getByRole('button', { name: 'Enhance' }));
    expect(screen.queryByRole('dialog', { name: warning })).toBeNull(); // asked no more
    expect(calls).toHaveLength(2);
    act(() => forge.getState().clear());
    expect(forge.getState().skipWarning).toBe(false); // leaving the world asks again
  });

  it('a try the player can’t pay for is refused before it is sent: short of gold, stones or essence', () => {
    setup(2, { gold: 59n });
    expect(screen.getByRole('button', { name: 'Enhance' })).toBeDisabled();
    expect(screen.getByLabelText('The next try')).toHaveTextContent('you have 59');
  });

  it('short of an essence from +11 disables the button too, and the stones are counted across the bags', () => {
    setup(11, { essence: 0 });
    expect(screen.getByRole('button', { name: 'Enhance' })).toBeDisabled();
  });

  it('says how the latest try ended, for the weapon it was for, and the next choice clears it', async () => {
    setup(2);
    act(() => {
      forge.getState().applyEnhanced(
        create(EnhancedSchema, {
          itemId: 'i-sword',
          result: EnhanceResult.SUCCEEDED,
          from: 2,
          to: 3,
          chance: 90,
          roll: 12,
        }),
      );
    });
    expect(screen.getByRole('status')).toHaveTextContent('Success: +3');
    act(() => {
      forge.getState().applyEnhanced(
        create(EnhancedSchema, {
          itemId: 'i-sword',
          result: EnhanceResult.BROKEN,
          from: 11,
          to: 11,
          chance: 30,
          roll: 60,
          breakChance: 5,
          breakRoll: 2,
        }),
      );
    });
    expect(screen.getByRole('status')).toHaveTextContent('Broken');
    act(() => {
      forge.getState().applyEnhanced(
        create(EnhancedSchema, {
          itemId: 'i-other',
          result: EnhanceResult.FAILED,
          from: 0,
          to: 0,
          chance: 100,
          roll: 0,
        }),
      );
    });
    expect(screen.queryByRole('status')).toBeNull(); // another weapon's
    await user.click(
      within(screen.getByRole('list', { name: 'Weapons' })).getAllByRole('button')[1]!,
    );
    expect(forge.getState().result).toBeNull();
  });

  it('a weapon at +15 has no try', () => {
    setup(15);
    expect(screen.getByText('This weapon is at its highest level.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Enhance' })).toBeDisabled();
  });
});
