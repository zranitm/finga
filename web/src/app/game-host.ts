// The game's port over the app's stores: what the world reads of them and tells them.
import type { GameHost } from '@/game/host';
import { character } from '@/state/character';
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
import { questPlayer, quests } from '@/state/quests';
import { settings } from '@/state/settings';
import { shop } from '@/state/shop';
import { skillBar } from '@/state/skill-bar';
import { statuses } from '@/state/statuses';
import { target } from '@/state/target';
import { teleport } from '@/state/teleport';
import { toasts } from '@/state/toasts';
import { ui } from '@/state/ui';
import { wardrobe } from '@/state/wardrobe';

export function storesHost(): GameHost {
  return {
    character: {
      now: () => character.getState().character,
      setHp: (hp) => {
        character.getState().setHp(hp);
      },
      setShield: (shield) => {
        character.getState().setShield(shield);
      },
      setDead: (dead) => {
        character.getState().setDead(dead);
      },
      onChange: (on) =>
        character.subscribe((now, before) => {
          if (now.character !== before.character) {
            on(now.character, before.character);
          }
        }),
    },
    settings: {
      zoom: () => settings.getState().zoom,
      setZoom: (zoom) => {
        settings.getState().setZoom(zoom);
      },
      walk: () => settings.getState().walk,
      keys: () => settings.getState().keys,
      printed: () => keyboardLayout.getState().printed,
    },
    skillBar: {
      slots: () => skillBar.getState().slots,
      cooldowns: () => skillBar.getState().cooldowns,
      buffs: () => skillBar.getState().buffs,
      cool: (skill, cooldown) => {
        skillBar.getState().cool(skill, cooldown);
      },
      buff: (b) => {
        skillBar.getState().buff(b);
      },
      endBuffs: (now) => {
        skillBar.getState().endBuffs(now);
      },
      showLive: (slots) => {
        skillBar.getState().showLive(slots);
      },
    },
    pouches: {
      state: () => pouches.getState(),
      setInReach: (ids) => {
        pouches.getState().setInReach(ids);
      },
      onPouches: (on) =>
        pouches.subscribe((now, before) => {
          if (now.pouches !== before.pouches) {
            on(now.pouches);
          }
        }),
    },
    windows: {
      open: () => ui.getState().windows,
      openWindow: (name) => {
        ui.getState().openWindow(name);
      },
      closeWindow: (name) => {
        ui.getState().closeWindow(name);
      },
      shopNpc: () => shop.getState().npcId,
      marketNpc: () => market.getState().npcId,
      forgeNpc: () => forge.getState().npcId,
      dialog: () => quests.getState().dialog,
    },
    map: {
      showMap: (...args) => {
        mapView.getState().showMap(...args);
      },
      inChannel: (channel) => {
        mapView.getState().inChannel(channel);
      },
      inArea: (area) => {
        mapView.getState().inArea(area);
      },
      mark: (marks) => {
        mapView.getState().mark(marks);
      },
      reset: () => {
        mapView.reset();
      },
      settle: (place, size) => {
        explored.getState().settle(place, size);
      },
      exploredPlace: () => explored.getState().held?.place,
      explore: (place, x, z, ground) => {
        explored.getState().walk(place, x, z, ground);
      },
    },
    match: () => pvp.getState().match,
    party: () => party.getState().party,
    partySpots: () => party.getState().spots,
    fieldBoss: () => fieldBoss.getState().boss,
    setFieldBossHp: (hp) => {
      fieldBoss.getState().setHp(hp);
    },
    questPlayer,
    onQuests: (on) =>
      quests.subscribe((now, before) => {
        if (now.log !== before.log) {
          on();
        }
      }),
    onInventory: (on) =>
      inventory.subscribe((now, before) => {
        if (now.slots !== before.slots) {
          on();
        }
      }),
    useTab: () => inventory.getState().slots.use,
    onChannel: (on) =>
      teleport.subscribe((now, before) => {
        if (now.started !== before.started || now.to !== before.to) {
          on(now.to);
        }
      }),
    endChannel: () => {
      teleport.getState().end();
    },
    onDrank: (on) =>
      combatLog.subscribe((now, before) => {
        const line = now.lines.at(-1);
        if (line?.kind === 'drank' && line !== before.lines.at(-1)) {
          on(line.hp);
        }
      }),
    drank: (template, hp) => {
      combatLog.getState().drank(template, hp);
    },
    energyShown: () => energy.getState().shown,
    spendEnergy: (seq, cost) => energy.getState().spend(seq, cost),
    toast: (text) => {
      toasts.getState().push(text);
    },
    setGroundLoading: (loading) => {
      connection.getState().setGroundLoading(loading);
    },
    setWorldStalled: (stalled) => {
      connection.getState().setWorldStalled(stalled);
    },
    showTarget: (t) => {
      target.getState().show(t);
    },
    showFighters: (f) => {
      fighters.getState().show(f);
    },
    showStatuses: (s) => {
      statuses.getState().show(s);
    },
    wear: (look) => {
      wardrobe.getState().wear(look);
    },
    setNearby: (players) => {
      nearby.getState().setNearby(players);
    },
    forgetNearby: () => {
      nearby.reset();
    },
  };
}
