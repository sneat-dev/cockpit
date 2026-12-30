/// <reference types="node" />
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { registerIonicons } from './register-ionicons';

// `nx test` runs in the workspace folder.
const app = 'apps/cockpit-app/src';
// The sign-in panel and the email link page are the only library screens that
// Cockpit shows. Their provider buttons carry their own icons.
const signIn = 'node_modules/@sneat/auth-ui/esm2022/lib/pages';

function iconTags(folder: string): string[] {
  return readdirSync(folder, { recursive: true, encoding: 'utf8' })
    .filter((file) => /\.(html|ts|js)$/.test(file) && !/\.spec\.ts$/.test(file))
    .flatMap((file) =>
      Array.from(
        // Compiled templates are strings, so their quotes and lines are escaped.
        readFileSync(join(folder, file), 'utf8')
          .replaceAll('\\"', '"')
          .replaceAll('\\n', ' ')
          .replace(/<!--[\s\S]*?-->/g, '')
          .matchAll(/<ion-icon\b[^>]*>/g),
        ([tag]) => tag.replace(/\s+/g, ' '),
      ),
    );
}
const nameOf = (tag: string) => / name="([^"]+)"/.exec(tag)?.[1];

describe('registerIonicons', () => {
  const tags = [...iconTags(app), ...iconTags(signIn)];

  it('registers exactly the icons that the screens use by name', () => {
    const { Ionicons } = window as unknown as {
      Ionicons?: { map: Map<string, string> };
    };
    Ionicons?.map.clear();
    registerIonicons();
    const { map } = (
      window as unknown as { Ionicons: { map: Map<string, string> } }
    ).Ionicons;
    // Each icon is stored by its import name too, such as `mailOutline`.
    const registered = [...map.keys()].filter((name) => !/[A-Z]/.test(name));
    const used = new Set(tags.flatMap((tag) => nameOf(tag) ?? []));
    // One from Cockpit and one from the library: both folders were read.
    expect(used).toContain('desktop-outline');
    expect(used).toContain('mail-outline');
    expect(registered.sort()).toEqual([...used].sort());
  });

  it('can check every icon, because none takes its name from code', () => {
    // Pass the icon itself with [icon] when it depends on state.
    expect(
      tags.filter((tag) => !nameOf(tag) && !tag.includes(' [icon]="')),
    ).toEqual([]);
  });
});
