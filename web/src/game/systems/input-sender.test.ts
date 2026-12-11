import { afterEach, describe, expect, it, vi } from 'vitest';

import { defaults } from '@/input/bindings';
import { bindKeyboard } from '@/input/keyboard';
import { openModal } from '@/lib/modals';
import type { Input } from '@/sim/input';

import { InputSender } from './input-sender';

const noInput: Input = { left: false, right: false, up: false, down: false, jump: false };

function sender() {
  const sent: { input: Input; tick: number }[] = [];
  const send = vi.fn<(input: Input, tick: number, view: number) => boolean>((input, tick) => {
    sent.push({ input, tick });
    return true;
  });
  return { s: new InputSender({ send, walk: () => false }), sent, send };
}

describe('InputSender', () => {
  it('sends exactly one Input per tick with consecutive tick numbers, including ticks where no key changed', () => {
    const { s, sent } = sender();
    s.press('right');
    for (let i = 0; i < 5; i++) {
      s.tickStart(0);
    }
    expect(sent.map((x) => x.tick)).toEqual([1, 2, 3, 4, 5]);
    expect(sent.every((x) => x.input.right && !x.input.left)).toBe(true);
    s.release('right');
    s.tickStart(0);
    expect(sent[5]).toEqual({ input: noInput, tick: 6 });
  });

  it.each([
    {
      name: 'a jump pressed and released between two tick boundaries goes out as jump: true for that tick, once',
      act: (s: InputSender) => {
        s.press('jump');
        s.release('jump');
      },
      first: { ...noInput, jump: true },
      second: noInput,
    },
    {
      name: 'a jump still held at the boundary is sent for every tick it is held',
      act: (s: InputSender) => {
        s.press('jump');
      },
      first: { ...noInput, jump: true },
      second: { ...noInput, jump: true },
    },
    {
      name: 'left and right together go out as both; the sim decides',
      act: (s: InputSender) => {
        s.press('left');
        s.press('right');
      },
      first: { ...noInput, left: true, right: true },
      second: { ...noInput, left: true, right: true },
    },
  ])('$name', ({ act, first, second }) => {
    const { s } = sender();
    act(s);
    expect(s.tickStart(0)).toEqual(first);
    expect(s.tickStart(0)).toEqual(second);
  });

  it('an input the socket did not send begins no tick: it answers null, and a jump tapped stays for the next', () => {
    let open = false;
    const sent: { input: Input; tick: number }[] = [];
    const s = new InputSender({
      send: (input, tick) => {
        if (open) sent.push({ input, tick });
        return open;
      },
      walk: () => false,
    });
    s.press('jump');
    s.release('jump');
    expect(s.tickStart(0)).toBeNull();
    expect(s.tickStart(0)).toBeNull();
    open = true;
    expect(s.tickStart(0)).toEqual({ ...noInput, jump: true });
    expect(sent.map((x) => x.tick)).toEqual([3]); // the refused ones took their numbers
  });

  it('releaseAll drops every held key and a jump tapped this tick', () => {
    const { s } = sender();
    s.press('left');
    s.press('up');
    s.press('jump');
    s.release('jump');
    s.releaseAll();
    expect(s.tickStart(0)).toEqual(noInput);
  });

  it('a refused send (socket closed) still advances the tick, so numbers stay consecutive when it reopens', () => {
    const sent: number[] = [];
    const s = new InputSender({
      send: (_input, tick) => {
        sent.push(tick);
        return tick !== 2;
      },
      walk: () => false,
    });
    s.tickStart(0);
    s.tickStart(0);
    s.tickStart(0);
    expect(sent).toEqual([1, 2, 3]);
  });

  it('sends each tick’s input with the view it was predicted at', () => {
    const { s, send } = sender();
    s.tickStart(42);
    expect(send).toHaveBeenLastCalledWith(noInput, 1, 42);
  });

  it('lets every key go on a held tick, a jump tapped too, keeping the walk mode, and the keys still down go on after it', () => {
    const sent: Input[] = [];
    const s = new InputSender({
      send: (input) => sent.push(input) > 0,
      walk: () => true,
    });
    s.press('right');
    s.press('jump');
    s.tickStart(0, true);
    s.tickStart(0);
    expect(sent).toEqual([
      { ...noInput, walk: true },
      { ...noInput, right: true, jump: true, walk: true },
    ]);
  });
});

describe('InputSender under the keyboard', () => {
  const unbinds: (() => void)[] = [];
  afterEach(() => {
    for (const unbind of unbinds.splice(0)) {
      unbind();
    }
  });

  it('a key held as a modal opens is let go at once, so no more movement goes out, and walks again only on its repeat once the modal closes', () => {
    const sent: Input[] = [];
    const sender = new InputSender({ send: (input) => sent.push(input) > 0, walk: () => false });
    unbinds.push(bindKeyboard({ target: sender, keys: () => defaults, typing: () => false }));
    const key = (type: 'keydown' | 'keyup', code: string, init: KeyboardEventInit = {}) =>
      window.dispatchEvent(new KeyboardEvent(type, { code, cancelable: true, ...init }));
    key('keydown', 'ArrowRight');
    sender.tickStart(0);
    const modal = openModal();
    try {
      sender.tickStart(0);
      key('keydown', 'ArrowRight', { repeat: true });
      sender.tickStart(0);
    } finally {
      modal.close();
    }
    expect(sent.map((i) => i.right)).toEqual([true, false, false]);
    key('keydown', 'ArrowRight', { repeat: true });
    sender.tickStart(0);
    expect(sent.at(-1)!.right).toBe(true);
  });
});
