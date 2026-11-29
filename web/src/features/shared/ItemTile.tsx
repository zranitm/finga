import type { CSSProperties } from 'react';

import { itemIcon } from '@/features/shared/itemIcons';
import { initials, starClass } from '@/features/shared/items';
import type { Tab } from '@/state/inventory';

export interface ItemTileContentProps {
  readonly template: string;
  readonly quantity?: number | undefined;
}

export interface ItemTileProps extends ItemTileContentProps {
  /** The tile's tab, which colours an icon-less tile's initials; Equip when left out. */
  readonly tab?: Tab | undefined;
}

/** What a slot draws for an item: its icon (the initials of one with none) and, with more than one, the quantity. The one place the picture is chosen. */
export function ItemTileContent({ template, quantity = 1 }: ItemTileContentProps) {
  const icon = itemIcon(template);
  return (
    <>
      {icon ? (
        <span
          className="slot-glyph"
          style={
            {
              '--icon': `url("${import.meta.env.BASE_URL}icons/items/${icon}.svg")`,
            } as CSSProperties
          }
          aria-hidden="true"
        />
      ) : (
        <span className="slot-icon" aria-hidden="true">
          {initials(template)}
        </span>
      )}
      {quantity > 1 && <span className="slot-qty">{quantity}</span>}
    </>
  );
}

/** A tile on its own: the star-coloured frame round the icon and quantity, as a slot draws it. */
export function ItemTile({ template, quantity, tab = 'equip' }: ItemTileProps) {
  return (
    <span className={`slot item-tile slot-${tab} ${starClass(template)}`} aria-hidden="true">
      <ItemTileContent template={template} quantity={quantity} />
    </span>
  );
}
