import { describe, expect, it, vi } from 'vitest';

import { Disposables } from './disposables';

describe('Disposables', () => {
  it('lets go of what it took last first, and hands back what it owns', () => {
    const gone: string[] = [];
    const bag = new Disposables();
    const thing = bag.own({ name: 'scene' }, (t) => gone.push(t.name));
    bag.own({ name: 'models' }, (t) => gone.push(t.name));
    bag.add(() => gone.push('place'));
    expect(thing.name).toBe('scene');
    bag.dispose();
    expect(gone).toEqual(['place', 'models', 'scene']);
  });

  it('is empty after, so a second dispose lets go of nothing, and takes more again', () => {
    const gone: number[] = [];
    const bag = new Disposables();
    bag.add(() => gone.push(1));
    bag.dispose();
    bag.dispose();
    bag.add(() => gone.push(2));
    bag.dispose();
    expect(gone).toEqual([1, 2]);
  });

  it('keeps going past one that throws, and throws the first error once all ran', () => {
    const gone: string[] = [];
    const bag = new Disposables();
    bag.add(() => gone.push('first made'));
    bag.add(() => {
      throw new Error('late');
    });
    bag.add(() => {
      throw new Error('early');
    });
    bag.add(() => gone.push('last made'));
    expect(() => {
      bag.dispose();
    }).toThrow('early');
    expect(gone).toEqual(['last made', 'first made']);
  });

  it('logs each error after the first, which would otherwise be lost', () => {
    const logged = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    const bag = new Disposables();
    bag.add(() => {
      throw new Error('second');
    });
    bag.add(() => {
      throw new Error('first');
    });
    expect(() => {
      bag.dispose();
    }).toThrow('first');
    expect(logged).toHaveBeenCalledTimes(1);
    expect(logged.mock.calls[0]?.[1]).toEqual(new Error('second'));
    logged.mockRestore();
  });
});
