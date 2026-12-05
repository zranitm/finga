// The forge (enhancement.md section 2): the player puts in a weapon, worn or from the bags, and sees the next level, its chance of success and, from +11, of breaking, what the try costs against what they have, and the attack before and after. Enhance tries once; the world's Enhanced message says how it ended. A try that can break asks first, unless the player ticked "don't ask again" this log-in.
import { useState } from 'react';

import { Button } from '@/components/Button';
import { Modal } from '@/components/Modal';
import { Gold } from '@/features/shared/Gold';
import { itemName, starClass, templateOf } from '@/features/shared/items';
import { ItemTile } from '@/features/shared/ItemTile';
import { useItemRequests } from '@/features/shared/useItemRequests';
import { WorldWindow } from '@/features/shared/WorldWindow';
import { useModalWindow } from '@/lib/useModalWindow';
import type { GameSocket } from '@/net/socket';
import { bonus, breakOfTry, tryFor } from '@/progression/enhance';
import type { Try } from '@/progression/enhance';
import { npcById } from '@/progression/quests';
import { EnhanceResult } from '@/protocol/messages';
import type { ItemView } from '@/protocol/messages';
import { forge } from '@/state/forge';
import { inventory, isTab, tabs } from '@/state/inventory';
import { wallet } from '@/state/wallet';

export interface ForgeWindowProps {
  readonly socket: Pick<GameSocket, 'request'>;
  readonly onClose: () => void;
}

export const FORGE_X = 520; // right of the blacksmith's dialog, which opens at 120

/** The weapons the player holds, the worn one first: the forge takes no other item. */
export function weaponsOf(worn: ItemView | null, bags: readonly (ItemView | null)[]): ItemView[] {
  const weapons = (it: ItemView | null): it is ItemView =>
    it !== null && templateOf(it.template)?.slot === 'weapon';
  return [worn, ...bags].filter(weapons);
}

/** How many of a template the player holds in their bags. */
export function held(template: string): number {
  const slots = inventory.getState().slots;
  return tabs
    .flatMap((t) => slots[t])
    .reduce((sum, it) => (it?.template === template ? sum + it.quantity : sum), 0);
}

/** The attack a weapon rolled, physical or magic. */
function rolledAttack(it: ItemView): number {
  return Math.max(it.stats?.physicalAttack ?? 0, it.stats?.magicAttack ?? 0);
}

const RESULT_TEXT: Readonly<Partial<Record<EnhanceResult, string>>> = {
  [EnhanceResult.SUCCEEDED]: 'Success',
  [EnhanceResult.FAILED]: 'Failed',
  [EnhanceResult.BROKEN]: 'Broken',
};

export function ForgeWindow({ socket, onClose }: ForgeWindowProps) {
  useModalWindow(onClose);
  const npcId = forge.use((s) => s.npcId);
  const result = forge.use((s) => s.result);
  const skipWarning = forge.use((s) => s.skipWarning);
  const gold = wallet.use((s) => s.gold);
  const equipment = inventory.use((s) => s.equipment);
  const slots = inventory.use((s) => s.slots);
  const [chosen, setChosen] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [dontAsk, setDontAsk] = useState(false);
  const { pending, notice, run } = useItemRequests('forge');
  if (!npcId) {
    return null;
  }
  const weapons = weaponsOf(
    equipment.weapon,
    slots.equip.filter((it) => it === null || isTab(it.tab)),
  );
  const weapon = weapons.find((w) => w.itemId === chosen) ?? weapons[0] ?? null;
  const t = weapon ? templateOf(weapon.template) : undefined;
  const next: Try | null = weapon && t ? tryFor(t.min_level ?? 1, weapon.enhancement) : null;
  const rolled = weapon ? rolledAttack(weapon) : 0;

  const needs = next
    ? [
        { item: next.stone, count: next.stones },
        ...(next.essence ? [{ item: next.essence, count: 1 }] : []),
      ]
    : [];
  const short =
    next !== null && (gold < BigInt(next.gold) || needs.some((n) => held(n.item) < n.count));
  const tried = result !== null && weapon !== null && result.itemId === weapon.itemId;
  const pendingTry = weapon !== null && pending.has(weapon.itemId);

  const enhance = () => {
    if (!weapon) {
      return;
    }
    setConfirming(false);
    forge.getState().dismiss();
    run(weapon.itemId, (key) =>
      socket.request('enhance', {
        idempotencyKey: key,
        npcId,
        itemId: weapon.itemId,
        at: weapon.enhancement,
      }),
    );
  };
  const press = () => {
    if (next && next.breakChance > 0 && !skipWarning) {
      setConfirming(true);
    } else {
      enhance();
    }
  };

  return (
    <WorldWindow
      name="forge"
      title={npcById(npcId)?.name ?? 'Forge'}
      onClose={onClose}
      initialX={FORGE_X}
      initialY={120}
      footer={
        notice && (
          <p className="error" role="alert">
            {notice}
          </p>
        )
      }
    >
      <div className="forge">
        <Gold className="forge-gold" />
        {weapons.length === 0 ? (
          <p className="muted">Bring a weapon, worn or in your bags.</p>
        ) : (
          <>
            <ul className="forge-weapons" aria-label="Weapons">
              {weapons.map((w) => (
                <li key={w.itemId}>
                  <button
                    type="button"
                    className={`forge-weapon ${starClass(w.template)}${w.itemId === weapon?.itemId ? ' forge-weapon-chosen' : ''}`}
                    aria-pressed={w.itemId === weapon?.itemId}
                    onClick={() => {
                      setChosen(w.itemId);
                      forge.getState().dismiss();
                    }}
                  >
                    <ItemTile template={w.template} />
                    <span>
                      {itemName(w.template, w.enhancement)}
                      {w.tab === '' ? ' (worn)' : ''}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
            {weapon && next && (
              <dl className="forge-numbers" aria-label="The next try">
                <dt>Next level</dt>
                <dd>
                  +{weapon.enhancement} → +{next.to}
                </dd>
                <dt>Chance of success</dt>
                <dd>{next.success}%</dd>
                {next.breakChance > 0 && (
                  <>
                    <dt>Chance of breaking</dt>
                    <dd className="forge-danger">{breakOfTry(next)}%</dd>
                  </>
                )}
                <dt>Attack</dt>
                <dd>
                  {rolled + bonus(rolled, weapon.enhancement)} → {rolled + bonus(rolled, next.to)}
                </dd>
                <dt>Gold</dt>
                <dd className={gold < BigInt(next.gold) ? 'forge-short' : undefined}>
                  {next.gold.toLocaleString('en-US')} (you have {gold.toLocaleString('en-US')})
                </dd>
                {needs.map((n) => (
                  <MaterialRow key={n.item} item={n.item} count={n.count} />
                ))}
              </dl>
            )}
            {weapon && !next && <p className="muted">This weapon is at its highest level.</p>}
            {tried && result && (
              <p
                className={`forge-result forge-result-${EnhanceResult[result.result]?.toLowerCase() ?? ''}`}
                role="status"
              >
                {result.result === EnhanceResult.SUCCEEDED
                  ? `Success: +${result.to}`
                  : (RESULT_TEXT[result.result] ?? '')}
              </p>
            )}
            {pendingTry && (
              <p className="forge-hammer" role="status" aria-label="Hammering">
                Hammering…
              </p>
            )}
            <Button
              variant="primary"
              disabled={!weapon || !next || short || pendingTry}
              onClick={press}
            >
              Enhance
            </Button>
          </>
        )}
      </div>
      {confirming && weapon && next && (
        <Modal title="This try can break your weapon" onClose={() => setConfirming(false)}>
          <p>
            {itemName(weapon.template, weapon.enhancement)} has a {breakOfTry(next)}% chance to
            break in this try, and a broken weapon is gone for good.
          </p>
          <label>
            <input
              type="checkbox"
              checked={dontAsk}
              onChange={(e) => setDontAsk(e.target.checked)}
            />{' '}
            Don’t ask again until I log out or reconnect
          </label>
          <div className="modal-actions">
            <Button
              variant="primary"
              onClick={() => {
                forge.getState().setSkipWarning(dontAsk);
                enhance();
              }}
            >
              Try
            </Button>
            <Button variant="quiet" onClick={() => setConfirming(false)}>
              Cancel
            </Button>
          </div>
        </Modal>
      )}
    </WorldWindow>
  );
}

function MaterialRow({ item, count }: { readonly item: string; readonly count: number }) {
  const have = inventory.use((s) =>
    tabs
      .flatMap((tab) => s.slots[tab])
      .reduce((sum, it) => (it?.template === item ? sum + it.quantity : sum), 0),
  );
  return (
    <>
      <dt>{itemName(item)}</dt>
      <dd className={have < count ? 'forge-short' : undefined}>
        {count} (you have {have})
      </dd>
    </>
  );
}
