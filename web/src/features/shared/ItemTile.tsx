import { initials, starClass } from '@/features/shared/items';

export interface ItemTileProps {
  readonly template: string;
  readonly quantity?: number | undefined;
  /** The tile's tab, which colours the icon; Equip when left out. */
  readonly tab?: string;
}

/** What a slot draws for an item: its icon and, with more than one, the quantity. The one place the picture is chosen. */
export function ItemTileContent({ template, quantity = 1 }: ItemTileProps) {
  return (
    <>
      <span className="slot-icon" aria-hidden="true">
        {initials(template)}
      </span>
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
