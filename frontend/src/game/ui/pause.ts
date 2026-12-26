import { storageOpen } from '../storage/rules';
import { placementKey } from '../placement/rules';
import { craftOpenKey } from '../craft/open';
import { inventoryOpenKey } from '../inventory/open';

type FlagRegistry = {
  get(key: string): unknown;
};

export function isPlayPaused(registry: FlagRegistry): boolean {
  return registry.get(storageOpen) === true || registry.get(placementKey) === true || registry.get(inventoryOpenKey) === true || registry.get(craftOpenKey) === true;
}
