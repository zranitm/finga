import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { defaults } from '@/input/bindings';
import { settings } from '@/state/settings';
import { teleport } from '@/state/teleport';
import { toasts } from '@/state/toasts';
import { ui } from '@/state/ui';
import { fakeControls } from '@/testing/controls';
import { resetStores } from '@/testing/reset-stores';

import { bindAppKeys } from './input';

describe('the app’s keys', () => {
  const game = fakeControls();
  let unbind = () => undefined as void;
  const press = (code: string) => {
    window.dispatchEvent(new KeyboardEvent('keydown', { code, cancelable: true }));
    window.dispatchEvent(new KeyboardEvent('keyup', { code, cancelable: true }));
  };
  const code = (action: keyof typeof defaults) => defaults[action][0]!;

  beforeEach(() => {
    resetStores();
    unbind = bindAppKeys(game);
  });
  afterEach(() => {
    unbind();
    for (const fn of Object.values(game)) {
      fn.mockReset();
    }
  });

  it('opens and closes a window, the chat and the top window itself, and tells the game nothing of them', () => {
    press(code('inventory'));
    expect(ui.getState().windows).toEqual(['inventory']);
    press(code('chat'));
    expect(ui.getState().chatOpen).toBe(true);
    press(code('close'));
    expect(ui.getState().windows).toEqual([]);
    expect(game.act).not.toHaveBeenCalled();
  });

  it('switches walk mode and says which', () => {
    press(code('walk'));
    expect([settings.getState().walk, toasts.getState().toasts.map((t) => t.text)]).toEqual([
      true,
      ['Walk'],
    ]);
    press(code('walk'));
    expect(settings.getState().walk).toBe(false);
  });

  it('gives the game what it answers, held keys by their press and release, and a movement ends a teleport channel', () => {
    teleport.getState().start({ channel: 2 });
    window.dispatchEvent(new KeyboardEvent('keydown', { code: code('left'), cancelable: true }));
    expect(teleport.getState().to).toBeNull();
    expect(game.press).toHaveBeenCalledWith('left', false);
    window.dispatchEvent(new KeyboardEvent('keyup', { code: code('left'), cancelable: true }));
    expect(game.release).toHaveBeenCalledWith('left');
    press(code('talk'));
    expect(game.act).toHaveBeenCalledWith('talk');
  });
});
