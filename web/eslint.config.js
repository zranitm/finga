// @ts-check
import { readdirSync, readFileSync } from 'node:fs';

import eslint from '@eslint/js';
import prettier from 'eslint-config-prettier';
import importX from 'eslint-plugin-import-x';
import reactHooks from 'eslint-plugin-react-hooks';
import globals from 'globals';
import tseslint from 'typescript-eslint';

// Top (generic) to bottom (specific): a folder imports only from layers above it, never its own layer.
const layers = [
  ['lib', 'config', 'gamedata'],
  ['protocol', 'sim', 'progression'],
  ['net', 'state', 'input', 'components'],
  ['game', 'features'],
  ['app'],
];

const gameLayers = ['systems', 'core', 'effects', 'world3d'];

/**
 * Each store a state module defines, by the module's path and the store's name.
 * @returns {{ name: string, importNames: string[], message: string, allowTypeImports: boolean }[]}
 */
function stores() {
  const dir = './src/state';
  return readdirSync(dir)
    .filter((f) => f.endsWith('.ts') && !f.endsWith('.test.ts'))
    .flatMap((f) => {
      const source = readFileSync(`${dir}/${f}`, 'utf8');
      return [...source.matchAll(/^export const (\w+) = defineStore/gm)].map((m) => ({
        name: `@/state/${f.slice(0, -3)}`,
        importNames: [m[1]],
        message: "the world reaches the app's stores through its GameHost (src/game/host.ts)",
        allowTypeImports: true,
      }));
    });
}

/**
 * @param {boolean} inGame whether the order inside game holds; a test may reach across it, to build what it tests with the real pieces
 * @returns {{ target: string, from: string, message: string }[]}
 */
function forbiddenImports(inGame) {
  const zones = [];
  layers.forEach((layer, depth) => {
    for (const folder of layer) {
      const banned = layers
        .slice(depth)
        .flat()
        .filter((other) => other !== folder);
      for (const other of banned) {
        zones.push({
          target: `./src/${folder}`,
          from: `./src/${other}`,
          message: `${folder} may not import from ${other} (its own or a lower layer)`,
        });
      }
    }
  });
  // Inside game, bottom to top: systems, core, effects, world3d; a folder imports only from those below it.
  gameLayers.forEach((folder, depth) => {
    for (const above of inGame ? gameLayers.slice(depth + 1) : []) {
      zones.push({
        target: `./src/game/${folder}`,
        from: `./src/game/${above}`,
        message: `game/${folder} may not import from game/${above}, which sits above it`,
      });
    }
  });
  // Features never import each other; app composes them.
  zones.push({
    target: './src/features/!(shared)',
    from: './src/features',
    message: 'a feature may not import another feature',
  });
  return zones;
}

export default tseslint.config(
  {
    ignores: [
      'dist',
      'coverage',
      'public',
      'src/gamedata',
      'src/protocol/gen',
      'node_modules',
      '**/*.lintfixture.ts',
    ],
  },
  eslint.configs.recommended,
  ...tseslint.configs.recommendedTypeChecked,
  ...tseslint.configs.stylisticTypeChecked,
  importX.flatConfigs.recommended,
  importX.flatConfigs.typescript,
  {
    // These two warn about the normal way of importing ESLint plugins (a default export that also has named exports); not worth the noise.
    rules: {
      'import-x/no-named-as-default': 'off',
      'import-x/no-named-as-default-member': 'off',
    },
  },
  {
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
      globals: { ...globals.browser },
    },
    plugins: { 'react-hooks': reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/consistent-type-imports': 'error',
      'import-x/no-restricted-paths': ['error', { zones: forbiddenImports(true) }],
      'import-x/no-cycle': 'error',
      'import-x/order': [
        'error',
        {
          groups: ['builtin', 'external', 'internal', 'parent', 'sibling'],
          'newlines-between': 'always',
          alphabetize: { order: 'asc', caseInsensitive: true },
        },
      ],
    },
    settings: {
      'import-x/resolver': { typescript: { project: './tsconfig.json' } },
    },
  },
  {
    files: ['src/game/**/*.test.{ts,tsx}'],
    rules: { 'import-x/no-restricted-paths': ['error', { zones: forbiddenImports(false) }] },
  },
  {
    files: ['src/game/world3d/world.ts'],
    rules: { 'no-restricted-imports': ['error', { paths: stores() }] },
  },
  {
    files: ['scripts/**/*.mjs', 'eslint.config.js', 'vite.config.ts', 'openapi-ts.config.ts'],
    languageOptions: { globals: { ...globals.node } },
  },
  {
    files: ['scripts/**/*.mjs', 'eslint.config.js'],
    ...tseslint.configs.disableTypeChecked,
  },
  prettier,
);
