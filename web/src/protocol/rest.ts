import type { SkillBar } from './gen/rest/types.gen';

// The REST contract's types, from the server's openapi.yaml (npm run gen writes them to gen/rest): the client, the stores and the tests name them here.
export type {
  Account,
  ArenaBuild,
  Character,
  Leaderboard,
  LeaderboardRow,
  PvpProfile,
  PvpStanding,
  Settings,
  SkillBar,
  Stats,
  Wardrobe,
} from './gen/rest/types.gen';

/** A skill bar's eight keys, as the contract fixes them. */
export type Bar = SkillBar['slots'];

/** The eight keys of slots, '' for each the list leaves out. */
export function barOf(slots: readonly string[]): Bar {
  const [a = '', b = '', c = '', d = '', e = '', f = '', g = '', h = ''] = slots;
  return [a, b, c, d, e, f, g, h];
}
