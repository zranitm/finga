// What the world reads of the app's state and tells it, in one place: the app implements it over its stores, so the world imports none of them.
import type { Player as QuestPlayer } from '@/progression/quests';
import type { CharacterState } from '@/state/character';
import type { ExploredState } from '@/state/explored';
import type { FieldBossState } from '@/state/field-boss';
import type { FightersState } from '@/state/fighters';
import type { InventoryState } from '@/state/inventory';
import type { KeyboardLayoutState } from '@/state/keyboard-layout';
import type { MapViewState } from '@/state/map-view';
import type { NearbyState } from '@/state/nearby';
import type { PartyState } from '@/state/party';
import type { PouchesState } from '@/state/pouches';
import type { PvpState } from '@/state/pvp';
import type { QuestsState } from '@/state/quests';
import type { SkillBarState } from '@/state/skill-bar';
import type { StatusesState } from '@/state/statuses';
import type { TargetState } from '@/state/target';
import type { Destination } from '@/state/teleport';
import type { WindowName } from '@/state/ui';
import type { WardrobeState } from '@/state/wardrobe';

type Stop = () => void;

/** The player's character, as the world draws and judges by it. */
export interface HostCharacter {
  /** The character as the latest message left it; null before the Welcome. */
  now(): CharacterState['character'];
  /** The newest frame's HP and shield, which the HUD shows. */
  setHp(hp: number): void;
  setShield(shield: number): void;
  setDead(dead: boolean): void;
  /** Hears a change to the character, with what it was. */
  onChange(
    on: (now: CharacterState['character'], before: CharacterState['character']) => void,
  ): Stop;
}

export interface HostSettings {
  zoom(): number;
  setZoom(zoom: number): void;
  walk(): boolean;
  keys(): Readonly<Record<string, string>>;
  /** The keys the keyboard's layout prints for each code; none before it is read. */
  printed(): KeyboardLayoutState['printed'];
}

export interface HostSkillBar {
  slots(): SkillBarState['slots'];
  cooldowns(): SkillBarState['cooldowns'];
  buffs(): SkillBarState['buffs'];
  cool: SkillBarState['cool'];
  buff: SkillBarState['buff'];
  /** Ends every buff, or those that ran out by now. */
  endBuffs(now?: number): void;
  /** What each key offers now, its follow-up where a chain gives one. */
  showLive(slots: readonly string[]): void;
}

export interface HostPouches {
  /** The pouches the player may take from, and those within reach. */
  state(): PouchesState;
  setInReach(ids: readonly number[]): void;
  onPouches(on: (pouches: PouchesState['pouches']) => void): Stop;
}

export interface HostWindows {
  open(): readonly WindowName[];
  openWindow(name: WindowName): void;
  closeWindow(name: WindowName): void;
  /** The NPC whose shop, broker or forge is open, and the one whose quest dialog is. */
  shopNpc(): string | null;
  marketNpc(): string | null;
  forgeNpc(): string | null;
  dialog(): QuestsState['dialog'];
}

export interface HostMap {
  /** Tells the map views the map the world built, its ground and waypoints. */
  showMap: MapViewState['showMap'];
  inChannel: MapViewState['inChannel'];
  inArea: MapViewState['inArea'];
  mark: MapViewState['mark'];
  /** Forgets the map, with the world's teardown. */
  reset(): void;
  /** The map of a place below, once the server sent it. */
  settle: ExploredState['settle'];
  exploredPlace(): string | undefined;
  explore: ExploredState['walk'];
}

/** What the world needs of the app. */
export interface GameHost {
  readonly character: HostCharacter;
  readonly settings: HostSettings;
  readonly skillBar: HostSkillBar;
  readonly pouches: HostPouches;
  readonly windows: HostWindows;
  readonly map: HostMap;
  /** The match the player is in, if any. */
  match(): PvpState['match'];
  party(): PartyState['party'];
  partySpots(): PartyState['spots'];
  fieldBoss(): FieldBossState['boss'];
  setFieldBossHp(hp: { readonly hp: number; readonly maxHp: number } | null): void;
  /** The quest dialog's and the player's facts, as the markers and talk judge them. */
  questPlayer(): QuestPlayer;
  onQuests(on: () => void): Stop;
  onInventory(on: () => void): Stop;
  /** The inventory's Use tab. */
  useTab(): InventoryState['slots']['use'];
  /** A teleport channel starts or ends. */
  onChannel(on: (to: Destination | null) => void): Stop;
  endChannel(): void;
  /** A potion drunk restored this much. */
  onDrank(on: (hp: number) => void): Stop;
  drank(template: string, hp: number): void;
  energyShown(): number;
  spendEnergy(seq: number, cost: number): () => void;
  toast(text: string): void;
  setGroundLoading(loading: boolean): void;
  setWorldStalled(stalled: boolean): void;
  showTarget: TargetState['show'];
  showFighters: FightersState['show'];
  showStatuses: StatusesState['show'];
  /** The look the player's figure wears, for the wardrobe. */
  wear: WardrobeState['wear'];
  /** The players the frames name on the map, for the window that lists them; none when the map is left. */
  setNearby: NearbyState['setNearby'];
  forgetNearby(): void;
}
