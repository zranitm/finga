import { arenaBuild } from '@/state/arena-build';
import { character } from '@/state/character';
import { chat } from '@/state/chat';
import { combat } from '@/state/combat';
import { combatLog } from '@/state/combat-log';
import { connection } from '@/state/connection';
import { energy } from '@/state/energy';
import { explored } from '@/state/explored';
import { fieldBoss } from '@/state/field-boss';
import { fighters } from '@/state/fighters';
import { forge } from '@/state/forge';
import { inventory } from '@/state/inventory';
import { keyboardLayout } from '@/state/keyboard-layout';
import { mapView } from '@/state/map-view';
import { market } from '@/state/market';
import { nearby } from '@/state/nearby';
import { party } from '@/state/party';
import { pouches } from '@/state/pouches';
import { pvp } from '@/state/pvp';
import { pvpProfile } from '@/state/pvp-profile';
import { quests } from '@/state/quests';
import { session } from '@/state/session';
import { settings } from '@/state/settings';
import { shop } from '@/state/shop';
import { skillBar } from '@/state/skill-bar';
import { statuses } from '@/state/statuses';
import { target } from '@/state/target';
import { teleport } from '@/state/teleport';
import { toasts } from '@/state/toasts';
import { trade } from '@/state/trade';
import { ui } from '@/state/ui';
import { wallet } from '@/state/wallet';
import { wardrobe } from '@/state/wardrobe';
import { waypoints } from '@/state/waypoints';

export function resetStores(): void {
  for (const store of [
    session,
    character,
    energy,
    inventory,
    wallet,
    market,
    forge,
    shop,
    party,
    quests,
    chat,
    combatLog,
    combat,
    connection,
    settings,
    keyboardLayout,
    ui,
    toasts,
    trade,
    nearby,
    skillBar,
    fieldBoss,
    target,
    statuses,
    mapView,
    explored,
    teleport,
    pvp,
    fighters,
    pouches,
    arenaBuild,
    pvpProfile,
    waypoints,
    wardrobe,
  ]) {
    store.reset();
  }
  settings.getState().setLoaded(true); // a test starts as an account whose settings were read; one about the read starts from false
}
