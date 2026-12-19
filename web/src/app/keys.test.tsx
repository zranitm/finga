import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { Modal } from '@/components/Modal';
import { CharacterWindow } from '@/features/character/CharacterWindow';
import { ChatBox } from '@/features/chat/ChatBox';
import { InventoryWindow } from '@/features/inventory/InventoryWindow';
import { MapWindow } from '@/features/map/MapWindow';
import { ShopWindow } from '@/features/shop/ShopWindow';
import { defaults } from '@/input/bindings';
import { bindKeyboard } from '@/input/keyboard';
import { isTyping } from '@/input/typing';
import { settings } from '@/state/settings';
import { shop } from '@/state/shop';
import { ui } from '@/state/ui';
import { fakePortrait } from '@/testing/portrait';
import { resetStores } from '@/testing/reset-stores';
import { user } from '@/testing/user';

import { layoutOf } from './layouts';

// The world's keys and windows together, as the world scene binds the keys and the overlay mounts the windows.
function Overlay() {
  const open = ui.use((s) => s.windows.includes('inventory'));
  const characterOpen = ui.use((s) => s.windows.includes('character'));
  const mapOpen = ui.use((s) => s.windows.includes('map'));
  const shopOpen = ui.use((s) => s.windows.includes('shop'));
  return (
    <>
      <ChatBox
        socket={{ request: vi.fn(() => Promise.resolve({})), isOpen: vi.fn(() => true) } as never}
        rest={{ putSettings: vi.fn() }}
      />
      {open && (
        <InventoryWindow
          socket={{ request: vi.fn() } as never}
          onClose={() => ui.getState().closeWindow('inventory')}
        />
      )}
      {characterOpen && (
        <CharacterWindow
          socket={{ request: vi.fn() } as never}
          figureIn={fakePortrait}
          onClose={() => ui.getState().closeWindow('character')}
        />
      )}
      {shopOpen && (
        <ShopWindow
          socket={{ request: vi.fn(() => new Promise(() => undefined)) } as never}
          onClose={() => ui.getState().closeWindow('shop')}
        />
      )}
      {mapOpen && (
        <MapWindow
          socket={{ request: vi.fn() } as never}
          layoutOf={layoutOf}
          onClose={() => ui.getState().closeWindow('map')}
        />
      )}
    </>
  );
}

describe('the world’s keys with windows open', () => {
  let unbind: (() => void) | undefined;
  const target = { press: vi.fn(), release: vi.fn(), releaseAll: vi.fn() };

  beforeEach(() => {
    resetStores();
    vi.clearAllMocks();
    unbind = bindKeyboard({
      target,
      keys: () => defaults,
      typing: isTyping,
      onAction: (action) => {
        if (action === 'inventory' || action === 'character' || action === 'map') {
          ui.getState().toggleWindow(action);
        } else if (action === 'chat') {
          ui.getState().openChat();
        } else if (action === 'close') {
          ui.getState().closeTopWindow();
        }
      },
    });
    render(<Overlay />);
  });

  afterEach(() => {
    unbind?.();
  });

  const inventoryWindow = () => screen.queryByRole('dialog', { name: 'Inventory' });
  const walks = async () => {
    target.press.mockClear();
    await user.keyboard('{ArrowRight>}');
    await user.keyboard('{/ArrowRight}');
    return target.press.mock.calls.some(([a]) => a === 'right');
  };

  it('C opens the character window beside the inventory, the player still walks, and C closes it again', async () => {
    const characterWindow = () => screen.queryByRole('dialog', { name: 'Character' });
    await user.keyboard('i');
    await user.keyboard('c');
    expect(characterWindow()).toHaveFocus();
    expect(inventoryWindow()).not.toBeNull();
    expect(await walks()).toBe(true);
    await user.keyboard('c');
    expect(characterWindow()).toBeNull();
    expect(inventoryWindow()).not.toBeNull();
  });

  it('M opens the map window, the player still walks, Esc closes it, and M typed in the chat opens nothing', async () => {
    const mapWindow = () => screen.queryByRole('dialog', { name: 'Map' });
    await user.keyboard('m');
    expect(mapWindow()).toHaveFocus();
    expect(await walks()).toBe(true);
    await user.keyboard('{Escape}');
    expect(mapWindow()).toBeNull();
    await user.keyboard('{Enter}');
    await user.keyboard('m');
    expect(mapWindow()).toBeNull();
    expect(screen.getByLabelText('Chat message')).toHaveValue('m');
  });

  it('the shop takes every game key, beside the inventory too: a held arrow presses nothing, and Esc closes the shop alone', async () => {
    await user.keyboard('i');
    expect(inventoryWindow()).not.toBeNull();
    act(() => {
      shop.getState().open('willowbrook_shopkeeper', { items: [], buyBack: [] } as never);
      ui.getState().openWindow('shop');
    });
    expect(await walks()).toBe(false);
    target.press.mockClear();
    await user.keyboard('{ArrowUp>}');
    await user.keyboard('{/ArrowUp}');
    expect(target.press).not.toHaveBeenCalled();
    await user.keyboard('{Escape}');
    expect(ui.getState().windows).not.toContain('shop');
    expect(await walks()).toBe(true); // the shop gone, the inventory open, the player walks again
  });

  it('the player walks with the inventory open, and I closes it again', async () => {
    await user.keyboard('i');
    expect(inventoryWindow()).toHaveFocus();
    expect(await walks()).toBe(true);
    await user.keyboard('i');
    expect(inventoryWindow()).toBeNull();
  });

  it('Settings over the world takes every key: I toggles nothing and the player stands, and Esc closes Settings alone, wherever its focus fell', async () => {
    await user.keyboard('i');
    const onClose = vi.fn();
    const modal = render(
      <Modal title="Settings" onClose={onClose}>
        <p>Key bindings</p>
      </Modal>,
    );
    (document.activeElement as HTMLElement).blur(); // a panel swapped inside drops the focus to the page
    await user.keyboard('i');
    expect(inventoryWindow()).not.toBeNull();
    expect(await walks()).toBe(false);
    await user.keyboard('{Escape}');
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(inventoryWindow()).not.toBeNull(); // the world's windows stay as they were
    modal.unmount();
    expect(await walks()).toBe(true);
  });

  it('closing the inventory with Esc leaves the player walking', async () => {
    await user.keyboard('i');
    await user.keyboard('{Escape}');
    expect(inventoryWindow()).toBeNull();
    expect(await walks()).toBe(true);
  });

  it('Esc closes the focused window, then the one left open once nothing has focus', async () => {
    const characterWindow = () => screen.queryByRole('dialog', { name: 'Character' });
    await user.keyboard('i');
    await user.keyboard('c');
    await user.keyboard('{Escape}');
    expect(characterWindow()).toBeNull();
    expect(document.activeElement).toBe(document.body);
    await user.keyboard('{Escape}');
    expect(inventoryWindow()).toBeNull();
  });

  it('a pressed window comes to the top, and Esc closes it first with nothing focused', async () => {
    const characterWindow = () => screen.queryByRole('dialog', { name: 'Character' });
    await user.keyboard('i');
    await user.keyboard('c');
    expect(inventoryWindow()!.style.zIndex).toBe('1');
    expect(characterWindow()!.style.zIndex).toBe('2');
    await user.click(screen.getByRole('tab', { name: 'Etc' }));
    expect(inventoryWindow()!.style.zIndex).toBe('2');
    expect(characterWindow()!.style.zIndex).toBe('1');
    act(() => (document.activeElement as HTMLElement).blur());
    await user.keyboard('{Escape}');
    expect(inventoryWindow()).toBeNull();
    expect(characterWindow()).not.toBeNull();
  });

  it('× closes the inventory, and the player walks after', async () => {
    await user.keyboard('i');
    await user.click(screen.getByRole('button', { name: 'Close Inventory' }));
    expect(inventoryWindow()).toBeNull();
    expect(await walks()).toBe(true);
  });

  it('Space with an inventory tab focused jumps, and the tab stays unpressed', async () => {
    await user.keyboard('i');
    const etc = screen.getByRole('tab', { name: 'Etc' });
    act(() => etc.focus());
    await user.keyboard(' ');
    expect(target.press).toHaveBeenCalledWith('jump', false);
    expect(etc).toHaveAttribute('aria-selected', 'false');
    await user.keyboard('{Enter}');
    expect(etc).toHaveAttribute('aria-selected', 'false');
    expect(screen.getByLabelText('Chat message')).toHaveFocus();
  });

  it('Enter in the chat sends the line and leaves the chat closed, the keys back with the game', async () => {
    await user.keyboard('{Enter}');
    await user.keyboard('hello{Enter}');
    expect(screen.queryByLabelText('Chat message')).toBeNull();
    expect(ui.getState().chatOpen).toBe(false);
    expect(await walks()).toBe(true);
  });

  it('Esc in the chat closes the chat only, not a window open behind it', async () => {
    await user.keyboard('i');
    await user.keyboard('{Enter}');
    await user.keyboard('{Escape}');
    expect(screen.queryByLabelText('Chat message')).toBeNull();
    expect(inventoryWindow()).not.toBeNull();
  });

  it('a pinned chat stays open: Esc gives the keys back to the game, and Enter takes the input again', async () => {
    act(() => settings.getState().setChatPinned(true));
    await user.keyboard('{Enter}');
    expect(screen.getByLabelText('Chat message')).toHaveFocus();
    await user.keyboard('{Escape}');
    expect(screen.getByLabelText('Chat message')).not.toHaveFocus();
    expect(await walks()).toBe(true);
    await user.keyboard('{Enter}');
    expect(screen.getByLabelText('Chat message')).toHaveFocus();
    await user.keyboard('again{Enter}');
    expect(screen.getByLabelText('Chat message')).not.toHaveFocus();
    await user.keyboard('{Enter}');
    expect(screen.getByLabelText('Chat message')).toHaveFocus();
  });

  it('Tab typed in the chat keeps it open with the input focused, so the next letters type and open no window', async () => {
    await user.keyboard('{Enter}');
    await user.keyboard('hi{Tab}i');
    expect(screen.getByLabelText('Chat message')).toHaveFocus();
    expect(screen.getByLabelText('Chat message')).toHaveValue('hii');
    expect(ui.getState().chatOpen).toBe(true);
    expect(inventoryWindow()).toBeNull();
  });

  it('typing in the chat keeps keys from the game, and leaving the chat gives them back', async () => {
    await user.keyboard('{Enter}');
    expect(screen.getByLabelText('Chat message')).toHaveFocus();
    expect(await walks()).toBe(false);
    await user.keyboard('i');
    expect(inventoryWindow()).toBeNull();
    await user.keyboard('{Escape}');
    expect(await walks()).toBe(true);
  });
});
