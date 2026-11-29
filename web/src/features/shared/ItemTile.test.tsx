import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { ItemTile } from './ItemTile';

describe('ItemTile', () => {
  it("draws the template's icon as a mask, with the quantity and the star frame", () => {
    const { container } = render(<ItemTile template="red_potion" quantity={4} tab="use" />);
    const tile = container.querySelector('.item-tile')!;
    expect(tile).toHaveClass('slot-use', 'stars-1');
    expect(tile.querySelector('.slot-glyph')).toHaveStyle(
      '--icon: url("/icons/items/lorc/potion-ball.svg")',
    );
    expect(tile.querySelector('.slot-qty')).toHaveTextContent('4');
    expect(tile.querySelector('.slot-icon')).toBeNull();
  });

  it('falls back to the initials for a template with no icon', () => {
    const { container } = render(<ItemTile template="mystery_box" />);
    expect(container.querySelector('.slot-glyph')).toBeNull();
    expect(container.querySelector('.slot-icon')).toHaveTextContent('my');
    expect(container.querySelector('.slot-qty')).toBeNull();
  });
});
