import { storageOpen } from '../storage/rules';
import { placementKey } from '../placement/rules';
import { craftOpenKey } from '../craft/open';
import { inventoryOpenKey } from '../inventory/open';

type FlagRegistry = {
  get(key: string): unknown;
};

export function isPlayPaused(registry: FlagRegistry): boolean {
  return movementMode(registry) !== 'normal';
}

export function movementMode(registry: FlagRegistry) {
  if (registry.get(storageOpen) || registry.get(inventoryOpenKey) || registry.get(craftOpenKey)) return 'paused';
  return registry.get(placementKey) ? 'placing' : 'normal';
}
