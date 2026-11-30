import { addIcons } from 'ionicons';
import * as ionicons from 'ionicons/icons';

// Register the full ionicons set so icons referenced by both Console pages and
// @sneat/auth-ui components resolve without runtime SVG fetches.
export function registerIonicons(): void {
  const icons = ionicons as unknown as Record<string, string>;
  const map: Record<string, string> = {};
  for (const key of Object.keys(icons)) {
    if (typeof icons[key] === 'string') {
      map[key] = icons[key];
    }
  }
  addIcons(map);
}
