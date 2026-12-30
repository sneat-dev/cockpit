/// <reference types="node" />
import { readFileSync } from 'node:fs';

// `nx test` runs in the workspace folder.
const rules = readFileSync('apps/cockpit-app/public/_headers', 'utf8')
  .split(/\n(?=\/)/)
  .map((block) => {
    const [path, ...headers] = block.trim().split(/\n\s*/);
    return { path, headers };
  });

// Cloudflare applies every rule that matches, and a splat matches anything.
function cacheControl(path: string): string[] {
  return rules
    .filter((rule) => {
      const [start, end] = rule.path.split('*');
      return end === undefined
        ? path === start
        : path.length >= start.length + end.length &&
            path.startsWith(start) &&
            path.endsWith(end);
    })
    .flatMap((rule) => rule.headers)
    .filter((header) => header.startsWith('Cache-Control:'));
}

describe('public/_headers', () => {
  it.each(['/main-IOCCC5ZY.js', '/chunk-6WS6DUSL.js', '/styles-OVDIGCN4.css'])(
    'keeps the hashed file %s for a year',
    (path) => {
      expect(cacheControl(path)).toEqual([
        'Cache-Control: public, max-age=31536000, immutable',
      ]);
    },
  );

  it.each([
    '/',
    '/index.html',
    '/portfolio',
    '/favicon.svg',
    '/components/repository-comparison.mjs',
  ])(
    'leaves %s to be checked on every visit, so a deploy shows at once',
    (path) => {
      expect(cacheControl(path)).toEqual([]);
    },
  );
});
