// An item's icon from game-icons.net, author/name under public/icons/items. Equipment shares one icon per kind (a weapon's by its class); each use and etc item has its own.
import { templateOf } from '@/features/shared/items';
import { pieceOfItem } from '@/progression/pieces';

const weaponByClass: Readonly<Record<string, string>> = {
  warrior: 'lorc/broadsword',
  bowman: 'delapouite/bow-arrow',
  thief: 'lorc/plain-dagger',
  magician: 'lorc/wizard-staff',
};
const club = 'delapouite/wood-club'; // a weapon of no class

const equipByKind: Readonly<Record<string, string>> = {
  hat: 'lorc/crested-helmet',
  top: 'delapouite/chest-armor',
  bottom: 'delapouite/leg-armor',
  gloves: 'delapouite/gloves',
  shoes: 'lorc/leather-boot',
  necklace: 'lorc/gem-pendant',
  earrings: 'delapouite/earrings',
  ring: 'delapouite/diamond-ring',
};

// A wardrobe piece's item, by its weapon kind or its slot.
const pieceByKind: Readonly<Record<string, string>> = {
  one_handed: weaponByClass.warrior!,
  knife: weaponByClass.thief!,
  staff: weaponByClass.magician!,
  crossbow: weaponByClass.bowman!,
  headwear: equipByKind.hat!,
  outfit: equipByKind.top!,
  wings: 'lorc/feathered-wing',
};

/** A piece whose item has an icon of its own, over its slot's. */
const pieceIcons: Readonly<Record<string, string>> = { bat_wings: 'lorc/bat-wing' };

const byTemplate: Readonly<Record<string, string>> = {
  red_potion: 'lorc/potion-ball',
  orange_potion: 'lorc/round-bottom-flask',
  white_potion: 'lorc/corked-tube',
  bat_wing: 'lorc/bat-wing',
  birb_feather: 'lorc/feather',
  boar_tusk: 'lorc/boar-tusks',
  elder_shell: 'lorc/turtle-shell',
  fine_whetstone: 'lorc/metal-bar',
  frost_gel: 'lorc/frozen-block',
  glacier_shell: 'lorc/ice-shield',
  gloom_core: 'lorc/crystal-eye',
  glow_gel: 'lorc/crystal-ball',
  glub_eye: 'lorc/eyeball',
  glub_jelly: 'lorc/jellyfish',
  great_plume: 'lorc/feathered-wing',
  grey_fang: 'lorc/tooth',
  ice_crystal: 'lorc/crystal-shine',
  ice_scale: 'delapouite/fish-scales',
  lionfish_spine: 'lorc/spiked-tail',
  moss_shell: 'lorc/turtle',
  moth_dust: 'lorc/butterfly',
  mushroom_cap: 'lorc/mushroom',
  orc_tooth: 'delapouite/orc-head',
  piranha_tooth: 'lorc/sharp-smile',
  puff_spore: 'lorc/cloud-ring',
  rime_fang: 'lorc/wolf-head',
  rough_whetstone: 'delapouite/stone-pile',
  sand_whisker: 'lorc/cat',
  scarab_shell: 'lorc/scarab-beetle',
  shade_wing: 'lorc/raven',
  shark_jaw: 'lorc/shark-jaws',
  slime_gel: 'delapouite/slime',
  snow_pelt: 'delapouite/animal-hide',
  spirit_essence: 'lorc/magic-swirl',
  spore_jelly: 'delapouite/jelly',
  spotted_tail: 'delapouite/fox-tail',
  starsteel_whetstone: 'lorc/crystal-bars',
  sun_gel: 'lorc/sun',
  swordfish_bill: 'lorc/sword-slice',
  toad_skin: 'lorc/frog',
  tomb_fang: 'lorc/tombstone',
  vulture_feather: 'lorc/vulture',
  wisp_essence: 'lorc/ghost',
};

/** The icon's path, author/name, or undefined for a template that has none (an unknown one). */
export function itemIcon(template: string): string | undefined {
  const piece = pieceOfItem(template);
  if (piece) {
    return (
      pieceIcons[piece.id] ?? pieceByKind[piece.slot === 'weapon' ? (piece.kind ?? '') : piece.slot]
    );
  }
  const t = templateOf(template);
  if (t?.tab !== 'equip') {
    return byTemplate[template];
  }
  return t.slot === 'weapon' ? (weaponByClass[t.class ?? ''] ?? club) : equipByKind[t.slot ?? ''];
}

/** Every icon path an item can show, for the credits. */
export const itemIconPaths: readonly string[] = [
  ...new Set([
    ...Object.values(weaponByClass),
    club,
    ...Object.values(equipByKind),
    ...Object.values(byTemplate),
  ]),
];
