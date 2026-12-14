import { fingerprintText } from './decision';
import { Inventory } from './inventory';

interface LocalFile {
  name: string;
  kind: 'file';
  getFile(): Promise<Pick<File, 'size' | 'text'>>;
}
export interface Folder {
  name: string;
  kind: 'directory';
  values(): AsyncIterable<Folder | LocalFile>;
}
export type Picker = (options: { mode: 'read' }) => Promise<Folder>;
export function picker(): Picker | undefined {
  const w = window as Window & { showDirectoryPicker?: Picker };
  return w.showDirectoryPicker?.bind(w);
}

const ignored = new Set([
  'node_modules',
  'vendor',
  'dist',
  'build',
  'coverage',
  'target',
]);
const files = new Set([
  'specscore.yaml',
  'domains/README.md',
  'docs/graveyard/README.md',
  'data/domains.json',
  'data/sites.json',
  'portfolio/focus.yaml',
  'data/ecosystem-map.yaml',
]);
const subdirs = new Set([
  'spec',
  'spec/ideas',
  'spec/ideas/archived',
  'spec/ideas/seeds',
  'docs',
  'docs/graveyard',
  'domains',
  'data',
  'websites',
  'portfolio',
  'portfolio/products',
  'portfolio/products/$records',
  'portfolio/projects',
  'portfolio/projects/$records',
  'portfolio/websites',
  'portfolio/websites/$records',
]);

export async function scan(root: Folder, signal: AbortSignal) {
  const inventory = new Inventory();
  let bytes = 0,
    entries = 0,
    reads = 0;
  async function visit(
    folder: Folder,
    base: string,
    depth: number,
    relative = '',
  ) {
    const children: (LocalFile | Folder)[] = [];
    try {
      for await (const child of folder.values()) {
        signal.throwIfAborted();
        if (++entries > 100000) {
          inventory.partial = true;
          return;
        }
        children.push(child);
      }
    } catch {
      signal.throwIfAborted();
      inventory.skipped++;
      return;
    }
    const checkout = !relative && children.some((c) => c.name === '.git');
    if (checkout) inventory.repository(base);
    for (const child of children) {
      signal.throwIfAborted();
      if (inventory.partial) return;
      if (child.name.startsWith('.') || ignored.has(child.name)) continue;
      const path = relative + child.name;
      const source = base + '/' + path;
      if (child.kind === 'directory') {
        if (relative === 'websites/') {
          inventory.site(child.name, source);
        } else if (
          subdirs.has(path) &&
          (relative ||
            checkout ||
            depth === 2 ||
            (depth === 0 && children.some((c) => c.name === 'specscore.yaml')))
        ) {
          await visit(child, base, depth, path + '/');
        } else if (!relative && !checkout && depth < 2) {
          await visit(child, source, depth + 1);
        }
        continue;
      }
      const idea =
        /^spec\/ideas\/((archived|seeds)\/)?[^/]+\.md$/.test(path) &&
        child.name !== 'README.md';
      const record =
        relative.startsWith('portfolio/') &&
        relative.endsWith('/$records/') &&
        child.name.endsWith('.yaml');
      if (!files.has(path) && !idea && !record) continue;
      if (++reads > 10000) {
        inventory.partial = true;
        return;
      }
      try {
        const file = await child.getFile();
        if (file.size > 1024 * 1024) {
          inventory.skipped++;
          continue;
        }
        bytes += file.size;
        if (bytes > 32 * 1024 * 1024) {
          inventory.partial = true;
          return;
        }
        signal.throwIfAborted();
        const text = await file.text();
        signal.throwIfAborted();
        const digest =
          idea || path === 'portfolio/focus.yaml' || record
            ? Array.from(
                new Uint8Array(
                  await crypto.subtle.digest(
                    'SHA-256',
                    new TextEncoder().encode(fingerprintText(text)),
                  ),
                ),
                (b) => b.toString(16).padStart(2, '0'),
              ).join('')
            : '';
        inventory.read(source, text, digest);
      } catch {
        signal.throwIfAborted();
        inventory.skipped++;
      }
    }
  }
  await visit(root, root.name, 0);
  signal.throwIfAborted();
  return inventory;
}
