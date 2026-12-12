// If a layer fixture is not flagged, its layer rule is not being enforced.
import { ESLint } from 'eslint';

const fixtures = [
  'src/lib/lower-layer-import.lintfixture.ts', // the app layers
  'src/game/core/upper-layer-import.lintfixture.ts', // the layers inside game
];
const rule = 'import-x/no-restricted-paths';

const eslint = new ESLint({
  overrideConfig: [{ ignores: ['!**/*.lintfixture.ts'] }],
});
let failed = false;
for (const fixture of fixtures) {
  const [result] = await eslint.lintFiles([fixture]);
  const hits = (result?.messages ?? []).filter((m) => m.ruleId === rule);
  if (hits.length === 0) {
    console.error(`check-layers: ${fixture} was not flagged by ${rule}`);
    failed = true;
  } else {
    console.log(`check-layers: ${rule} flags ${fixture} (${hits[0].message})`);
  }
}
if (failed) {
  process.exit(1);
}
