import { storageOpen } from '../storage/rules';
import { placementKey } from '../placement/rules';
import { craftOpenKey } from '../craft/open';
import { inventoryOpenKey } from '../inventory/open';

export const guideOpen = 'guideOpen';
export const settingsOpen = 'settingsOpen';

type FlagRegistry = {
  get(key: string): unknown;
};

export function isPlayPaused(registry: FlagRegistry): boolean {
  return movementMode(registry) !== 'normal';
}

export function movementMode(registry: FlagRegistry) {
  if (registry.get(guideOpen) || registry.get('personOpen') || registry.get(settingsOpen) || registry.get(storageOpen) || registry.get(inventoryOpenKey) || registry.get(craftOpenKey)) return 'paused';
  return registry.get(placementKey) ? 'placing' : 'normal';
}
