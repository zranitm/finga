// The map views over a place below (dungeon-maps.md section 5): dark where nothing is uncovered, its camps, gates and crowns shown once their spots are, the player's and the party's dots always, and the window's header saying how much is explored.
import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { terrain } from '@/sim/terrain';
import { explored } from '@/state/explored';
import { mapView, NO_GROUND } from '@/state/map-view';
import { drawsImages } from '@/testing/canvas-image';
import type { Drawn } from '@/testing/canvas-image';
import { resetStores } from '@/testing/reset-stores';

import { MapMarks } from './MapMarks';
import { MapWindow } from './MapWindow';
import { Minimap } from './Minimap';

const SIZE = [384, 256] as const; // Greyfang Cave: camps at (70, 108), (100, 134), (296, 106), (162, 198), (222, 198); its gate up at (192, 32)
const FLAT = terrain(1, 385, 257, new Float32Array(385 * 257), 0.7); // no rock: every cell open
const [W, H] = [192, 128];

/** The server's map of nothing yet, as Explored sends it: the run format, one run of every cell unset. */
const blank = () => {
  const bytes: number[] = [1];
  for (let n = W * H; ; n >>= 7) {
    bytes.push(n > 127 ? (n & 0x7f) | 0x80 : n);
    if (n <= 127) {
      return new Uint8Array(bytes);
    }
  }
};

function enter(done = 0, total = 100) {
  act(() => {
    mapView.getState().showMap('greyfang_cave', SIZE, NO_GROUND, []);
    explored
      .getState()
      .applyExplored({ place: 'greyfang_cave', cells: blank(), explored: done, reachable: total });
    explored.getState().settle('greyfang_cave', SIZE);
  });
}

const walk = (x: number, z: number) =>
  act(() => explored.getState().walk('greyfang_cave', x, z, FLAT));

function plan() {
  return render(
    <svg>
      <MapMarks unit={1} />
    </svg>,
  ).container;
}

describe('a place below’s map views', () => {
  let drawn: Drawn[];
  beforeEach(() => {
    resetStores();
    drawn = drawsImages();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('draws the dark over what nothing has uncovered, and its camps only where they are uncovered', () => {
    enter();
    walk(70, 108);
    const svg = plan();
    expect(svg.querySelector('.map-dark')).not.toBeNull();
    expect(svg.querySelectorAll('.map-spawn')).toHaveLength(1);
    expect(svg.querySelector('.map-spawn')!.getAttribute('cx')).toBe('70');
    walk(100, 134);
    expect(svg.querySelectorAll('.map-spawn')).toHaveLength(2);
  });

  it('shows a gate once its cell is uncovered and not before', () => {
    enter();
    const svg = plan();
    expect(svg.querySelectorAll('.map-portal')).toHaveLength(0);
    walk(192, 32);
    expect(svg.querySelectorAll('.map-portal')).toHaveLength(1);
  });

  it('always shows the player’s own dot and the party’s, on dark ground', () => {
    enter();
    act(() =>
      mapView.getState().mark({
        me: { x: 40, z: 40, yaw: 0 },
        party: [{ id: 'c-robin', name: 'Robin', x: 300, z: 200 }],
        lock: null,
        boss: null,
      }),
    );
    const svg = plan();
    expect(svg.querySelector('.map-me')).not.toBeNull();
    expect(svg.querySelector('.map-party[data-id="c-robin"]')).not.toBeNull();
  });

  it('draws no dark over a map that keeps none', () => {
    act(() => mapView.getState().showMap('greyfang_cave', SIZE, NO_GROUND, []));
    const svg = plan();
    expect(svg.querySelector('.map-dark')).toBeNull();
    expect(svg.querySelectorAll('.map-spawn')).toHaveLength(5);
  });

  it('puts the dark over the minimap too', () => {
    enter();
    walk(70, 108);
    act(() =>
      mapView.getState().mark({ me: { x: 70, z: 108, yaw: 0 }, party: [], lock: null, boss: null }),
    );
    render(<Minimap />);
    const svg = screen.getByRole('img', { name: 'Minimap' });
    expect(svg.querySelector('.map-dark')).not.toBeNull();
  });

  it('the window says how much is explored, of what a player can reach, and nothing off a place', () => {
    const request = vi.fn(() => new Promise(() => undefined));
    enter(64, 100);
    render(
      <MapWindow socket={{ request, sequence: 1 } as never} layoutOf={vi.fn()} onClose={vi.fn()} />,
    );
    expect(screen.getByText('Explored 64%')).toBeInTheDocument();
    act(() => explored.getState().clear());
    expect(screen.queryByText(/^Explored/)).not.toBeInTheDocument();
  });

  it('names a camp and marks a waypoint only where their cells are uncovered', () => {
    const request = vi.fn(() => new Promise(() => undefined));
    const waypoints = [
      { id: 'gate_wp', name: 'Gate', x: 192, z: 34, y: 0, main: false },
      { id: 'deep_wp', name: 'Deep', x: 300, z: 200, y: 0, main: false },
    ];
    act(() => {
      mapView.getState().showMap('greyfang_cave', SIZE, NO_GROUND, waypoints);
      explored
        .getState()
        .applyExplored({ place: 'greyfang_cave', cells: blank(), explored: 0, reachable: 100 });
      explored.getState().settle('greyfang_cave', SIZE);
    });
    const { container } = render(
      <MapWindow socket={{ request, sequence: 1 } as never} layoutOf={vi.fn()} onClose={vi.fn()} />,
    );
    expect(container.querySelectorAll('.map-waypoint, .map-label-spawn')).toHaveLength(0);
    walk(192, 33);
    expect(container.querySelectorAll('.map-waypoint[data-waypoint="gate_wp"]')).toHaveLength(1);
    expect(container.querySelectorAll('.map-waypoint[data-waypoint="deep_wp"]')).toHaveLength(0);
    expect(container.querySelectorAll('.map-label-spawn')).toHaveLength(0);
    walk(70, 108);
    expect(container.querySelectorAll('.map-label-spawn').length).toBeGreaterThan(0);
  });

  it('rounds the percentage down, so 100% is everything', () => {
    const request = vi.fn(() => new Promise(() => undefined));
    enter(995, 1000);
    render(
      <MapWindow socket={{ request, sequence: 1 } as never} layoutOf={vi.fn()} onClose={vi.fn()} />,
    );
    expect(screen.getByText('Explored 99%')).toBeInTheDocument();
  });

  it('the minimap draws the dark once while the player walks, and runs no filter for it', () => {
    enter();
    walk(70, 108);
    act(() =>
      mapView.getState().mark({ me: { x: 70, z: 108, yaw: 0 }, party: [], lock: null, boss: null }),
    );
    render(<Minimap />);
    const svg = screen.getByRole('img', { name: 'Minimap' });
    const first = svg.querySelector('.map-dark');
    const before = drawn.length;
    for (let x = 71; x < 76; x += 0.5) {
      // ten position updates a second, inside cells already uncovered
      act(() =>
        mapView.getState().mark({ me: { x, z: 108, yaw: 0 }, party: [], lock: null, boss: null }),
      );
    }
    expect(drawn).toHaveLength(before);
    expect(svg.querySelector('.map-dark')).toBe(first);
    expect(svg.querySelector('feGaussianBlur, filter, [filter]')).toBeNull();
    walk(76, 108); // a step into a new cell uncovers more
    expect(drawn.length).toBeGreaterThan(before);
  });
});
