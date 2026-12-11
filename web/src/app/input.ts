// The keyboard, bound once for the play screen: the app's own actions are answered here, and the game's go through its controls.
import type { GameControls } from '@/game/view';
import { isMovement } from '@/input/actions';
import { keyTable } from '@/input/bindings';
import { bindKeyboard } from '@/input/keyboard';
import { isTyping } from '@/input/typing';
import { settings } from '@/state/settings';
import { teleport } from '@/state/teleport';
import { toasts } from '@/state/toasts';
import { isKeyWindow, ui } from '@/state/ui';

export function bindAppKeys(game: GameControls): () => void {
  return bindKeyboard({
    target: {
      press: (action, again) => {
        if (isMovement(action)) {
          teleport.getState().end(); // the next input carries the key, which the server cancels the channel for
        }
        game.press(action, again);
      },
      release: (action) => {
        game.release(action);
      },
      releaseAll: () => {
        game.releaseAll();
      },
    },
    keys: () => keyTable(settings.getState().keys),
    typing: isTyping,
    onAction: (action) => {
      if (isKeyWindow(action)) {
        ui.getState().toggleWindow(action);
        return;
      }
      switch (action) {
        case 'walk': {
          const walk = !settings.getState().walk;
          settings.getState().setWalk(walk); // the next input carries it; saved with the zoom
          toasts.getState().push(walk ? 'Walk' : 'Sprint', 'info');
          return;
        }
        case 'chat':
          ui.getState().openChat();
          return;
        case 'close':
          ui.getState().closeTopWindow();
          return;
        default:
          game.act(action);
      }
    },
  });
}
