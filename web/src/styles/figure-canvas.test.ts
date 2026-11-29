import { readFileSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

const css = readFileSync(join(__dirname, 'global.css'), 'utf8');

function rule(selector: string): string {
  const at = css.indexOf(`\n${selector} {`);
  expect(at, `${selector} in global.css`).toBeGreaterThan(-1);
  return css.slice(at, css.indexOf('}', at));
}

// The portrait sizes a figure's canvas buffer to the screen's pixels, so a canvas whose CSS size follows the buffer grows each frame where the device ratio is over 1; jsdom lays nothing out, so the rules are read.
describe('a figure canvas', () => {
  it.each(['.character-figure', '.wardrobe-figure'])('%s has a size of its own', (selector) => {
    const body = rule(selector);
    expect(
      body.includes('contain: size') ||
        (/\n\s*width: \d+px/.test(body) && /\n\s*height: \d+px/.test(body)),
    ).toBe(true);
  });
});
