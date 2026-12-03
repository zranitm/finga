// The character's gold, with its icon: under the minimap and in the inventory's footer (economy.md section 9).
import type { CSSProperties } from 'react';

import { goldText, wallet } from '@/state/wallet';

import { hudIcons } from './hudIcons';

const GOLD_STYLE = {
  '--icon': `url("${import.meta.env.BASE_URL}icons/hud/${hudIcons.gold}.svg")`,
} as CSSProperties;

/** The gold in the wallet, a line of its own under className. */
export function Gold({ className }: { readonly className: string }) {
  const gold = wallet.use((s) => s.gold);
  return (
    <p className={className} aria-label={`Gold: ${goldText(gold)}`}>
      <span className="gold-icon" style={GOLD_STYLE} aria-hidden="true" />
      {goldText(gold)}
    </p>
  );
}
