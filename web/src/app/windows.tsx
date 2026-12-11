// The windows of the world: each name in the UI store's list draws one component, in that list's order.
import { Fragment } from 'react';
import type { ReactElement } from 'react';

import { CharacterWindow } from '@/features/character/CharacterWindow';
import { ForgeWindow } from '@/features/forge/ForgeWindow';
import { InventoryWindow } from '@/features/inventory/InventoryWindow';
import { LootWindow } from '@/features/loot/LootWindow';
import { MapWindow } from '@/features/map/MapWindow';
import { MarketWindow } from '@/features/market/MarketWindow';
import { NpcWindow } from '@/features/npc/NpcWindow';
import { PartyWindow } from '@/features/party/PartyWindow';
import { ArenaWindow } from '@/features/pvp/ArenaWindow';
import type { BoardReader } from '@/features/pvp/boards';
import { QuestLog } from '@/features/quests/QuestLog';
import { ShopWindow } from '@/features/shop/ShopWindow';
import { SkillWindow } from '@/features/skills/SkillWindow';
import { TradeWindow } from '@/features/trade/TradeWindow';
import { Wardrobe } from '@/features/wardrobe/Wardrobe';
import { ui, windowNames } from '@/state/ui';
import type { WindowName } from '@/state/ui';
import type { Portrait } from '@/state/wardrobe';

import { layoutOf } from './layouts';
import type { Services } from './services';

interface Context {
  readonly socket: Services['socket'];
  readonly rest: Services['rest'];
  readonly me: string;
  readonly board: BoardReader;
  /** A character drawn into a window's canvas, as the game draws one. */
  readonly figureIn: (canvas: HTMLCanvasElement) => Portrait;
  readonly onClose: () => void;
}

const windows: Record<WindowName, (c: Context) => ReactElement> = {
  party: (c) => <PartyWindow socket={c.socket} me={c.me} onClose={c.onClose} />,
  inventory: (c) => <InventoryWindow socket={c.socket} onClose={c.onClose} />,
  character: (c) => <CharacterWindow socket={c.socket} figureIn={c.figureIn} onClose={c.onClose} />,
  skills: (c) => <SkillWindow socket={c.socket} onClose={c.onClose} />,
  quests: (c) => <QuestLog socket={c.socket} onClose={c.onClose} />,
  map: (c) => <MapWindow socket={c.socket} layoutOf={layoutOf} onClose={c.onClose} />,
  arena: (c) => <ArenaWindow socket={c.socket} board={c.board} onClose={c.onClose} />,
  npc: (c) => <NpcWindow socket={c.socket} onClose={c.onClose} />,
  shop: (c) => <ShopWindow socket={c.socket} onClose={c.onClose} />,
  trade: (c) => <TradeWindow socket={c.socket} me={c.me} onClose={c.onClose} />,
  market: (c) => <MarketWindow socket={c.socket} onClose={c.onClose} />,
  forge: (c) => <ForgeWindow socket={c.socket} onClose={c.onClose} />,
  loot: (c) => <LootWindow socket={c.socket} onClose={c.onClose} />,
  wardrobe: (c) => (
    <Wardrobe socket={c.socket} rest={c.rest} figureIn={c.figureIn} onClose={c.onClose} />
  ),
};

export function Windows(props: Omit<Context, 'onClose'>) {
  const open = ui.use((s) => s.windows);
  return (
    <div className="windows">
      {windowNames
        .filter((name) => open.includes(name))
        .map((name) => (
          <Fragment key={name}>
            {windows[name]({ ...props, onClose: () => ui.getState().closeWindow(name) })}
          </Fragment>
        ))}
    </div>
  );
}
