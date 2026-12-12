// A deliberate layer violation inside game; scripts/check-layers.mjs asserts ESLint flags it.
import type { Fx } from '../effects/fx';

export type Fixture = Fx;
