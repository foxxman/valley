import { AssetKey } from '../assets';

export function isPlaceable(kind: string | null | undefined): kind is 'chest' | 'workbench' {
  return kind === AssetKey.Chest || kind === AssetKey.Workbench;
}
