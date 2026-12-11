// Which windows are open and in what order, and whether the chat input is asked to take focus; what has the keyboard is read from the focus itself.
import { defineStore } from './store';

/** The windows, in the order they are drawn; a key opens some, and some end with the map the player is on. */
const WINDOWS = {
  party: { key: true },
  inventory: { key: true },
  character: { key: true },
  skills: { key: true },
  quests: { key: true },
  map: { key: true },
  arena: { key: true },
  npc: { endsWithMap: true },
  shop: { endsWithMap: true },
  trade: { endsWithMap: true },
  market: { endsWithMap: true },
  forge: { endsWithMap: true },
  loot: {},
  wardrobe: { key: true },
} as const satisfies Record<string, { readonly key?: true; readonly endsWithMap?: true }>;

export type WindowName = keyof typeof WINDOWS;

export const windowNames = Object.keys(WINDOWS) as readonly WindowName[];

function windowsWith(flag: 'key' | 'endsWithMap'): readonly WindowName[] {
  return windowNames.filter((name) => flag in WINDOWS[name]);
}

const keyWindows = windowsWith('key');

/** Whether a key's action toggles a window, named as the action is. */
export function isKeyWindow(action: string): action is WindowName {
  return keyWindows.includes(action as WindowName);
}

/** The windows tied to the map the player is on. */
export const mapWindows = windowsWith('endsWithMap');

export interface UiState {
  /** The open windows, the top-most last. */
  readonly windows: readonly WindowName[];
  /** Asks the chat input to take focus. */
  readonly chatOpen: boolean;
  /** Why the last item request was refused, and the window it came from: the next request anywhere makes it stale. */
  readonly itemNotice: { readonly from: WindowName; readonly text: string } | null;
  /** Shows text in from; null clears whatever notice is up. */
  setItemNotice(from: WindowName, text: string | null): void;
  /** Closes an open window, else opens it on top. */
  toggleWindow(name: WindowName): void;
  openChat(): void;
  closeChat(): void;
  /** Opens a window on top, or brings an open one there. */
  openWindow(name: WindowName): void;
  closeWindow(name: WindowName): void;
  /** Escape's: the top-most window, whatever has focus. */
  closeTopWindow(): void;
}

const without = (windows: readonly WindowName[], name: WindowName) =>
  windows.filter((w) => w !== name);

export const ui = defineStore<UiState>(
  (set, get) => ({
    windows: [],
    chatOpen: false,
    itemNotice: null,
    setItemNotice: (from, text) => {
      set({ itemNotice: text === null ? null : { from, text } });
    },
    openChat: () => {
      if (!get().chatOpen) {
        set({ chatOpen: true });
      }
    },
    closeChat: () => {
      if (get().chatOpen) {
        set({ chatOpen: false });
      }
    },
    toggleWindow: (name) => {
      if (get().windows.includes(name)) {
        get().closeWindow(name);
      } else {
        set({ windows: [...get().windows, name] });
      }
    },
    openWindow: (name) => {
      const { windows } = get();
      if (windows.at(-1) !== name) {
        set({ windows: [...without(windows, name), name] });
      }
    },
    closeWindow: (name) => {
      const { windows, itemNotice } = get();
      if (windows.includes(name)) {
        // A window opened again starts without the notice it closed with.
        set({
          windows: without(windows, name),
          itemNotice: itemNotice?.from === name ? null : itemNotice,
        });
      }
    },
    closeTopWindow: () => {
      const top = get().windows.at(-1);
      if (top !== undefined) {
        get().closeWindow(top);
      }
    },
  }),
  { scope: 'app' },
);
