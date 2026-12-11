// Gold, loot, the forge, the market and the wardrobe’s pieces.
import { itemName, starMarks, starsOf } from '@/features/shared/items';
import type { GameSocket } from '@/net/socket';
import { pieceById } from '@/progression/pieces';
import { LootKind } from '@/protocol/messages';
import type { Data } from '@/protocol/messages';
import { character } from '@/state/character';
import { combatLog } from '@/state/combat-log';
import { forge } from '@/state/forge';
import { toasts } from '@/state/toasts';
import { goldText, wallet } from '@/state/wallet';
import { wardrobe } from '@/state/wardrobe';

const RARE_STARS = 4;

/** An item of 4★ and up taken, by this player or a party member, also shows as a toast. */
function toastRareFind(d: Data<'loot'>): void {
  if (d.kind !== LootKind.TAKEN) {
    return;
  }
  const mine = d.ownerId === character.getState().character?.id;
  for (const { template } of d.items.filter((it) => starsOf(it.template) >= RARE_STARS)) {
    const what = `${itemName(template)} ${starMarks(template)}`;
    toasts.getState().push(mine ? `Took ${what}` : `${d.ownerName} took ${what}`, 'info');
  }
}

export function itemsHandlers(socket: GameSocket): (() => void)[] {
  return [
    socket.on('walletChanged', (m) => {
      wallet.getState().applyWalletChanged(m.d);
      combatLog.getState().applyWalletChanged(m.d);
    }),
    socket.on('enhanced', (m) => {
      forge.getState().applyEnhanced(m.d);
    }),
    socket.on('marketSold', (m) => {
      const { template, quantity, price, fee } = m.d;
      toasts
        .getState()
        .push(
          `Sold: ${quantity > 1 ? `${quantity} × ` : ''}${itemName(template)} for ${goldText(price)} gold (fee ${goldText(fee)})`,
          'info',
        );
    }),
    socket.on('loot', (m) => {
      combatLog.getState().applyLoot(m.d);
      toastRareFind(m.d);
    }),
    socket.on('piecesAdded', (m) => {
      for (const p of m.d.pieces) {
        if (!wardrobe.getState().added.has(p.id)) {
          toasts.getState().push(`New in your wardrobe: ${pieceById(p.id)?.name ?? p.id}`, 'info'); // once: a replayed add tells of its piece again
        }
        wardrobe.getState().add(p.id);
      }
    }),
  ];
}
