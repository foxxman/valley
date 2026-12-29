import { isFurnishing } from '../world/features';
import { heldItem } from '../visual/heldItems';
import { ASSET_URLS, AssetKey, buildingUrl } from '../assets';

/** Known item icons. A missing key leaves the cell labeled with the item name. */
const itemIcons: Record<string, string> = {
  [AssetKey.DrySheaf]: ASSET_URLS[AssetKey.DrySheaf],
  [AssetKey.Straw]: ASSET_URLS[AssetKey.Straw],
  [AssetKey.Bale]: ASSET_URLS[AssetKey.Bale],
  [AssetKey.Rack]: ASSET_URLS[AssetKey.Rack],
  [AssetKey.ThreshingFloor]: ASSET_URLS[AssetKey.ThreshingFloor],
  [AssetKey.WheatGrain]: ASSET_URLS[AssetKey.WheatGrain],
  [AssetKey.WheatSheaf]: ASSET_URLS[AssetKey.WheatSheaf],
  [AssetKey.WoodPost]: ASSET_URLS[AssetKey.WoodPost],
  [AssetKey.RoofTile]: ASSET_URLS[AssetKey.RoofTile],
  'wood-bridge': buildingUrl('bridge/10'),
  'wood-wall': buildingUrl('wall/00'),
  'wood-door': buildingUrl('door/h_closed'),
  'wood-floor': buildingUrl('floor/h0'),
  [AssetKey.Flower0]: ASSET_URLS[AssetKey.Flower0],
  [AssetKey.Flower1]: ASSET_URLS[AssetKey.Flower1],
  [AssetKey.Flower2]: ASSET_URLS[AssetKey.Flower2],
  [AssetKey.Flower3]: ASSET_URLS[AssetKey.Flower3],
  [AssetKey.Wood]: ASSET_URLS[AssetKey.Wood],
  [AssetKey.ItemStone]: ASSET_URLS[AssetKey.ItemStone],
  [AssetKey.Workbench]: ASSET_URLS[AssetKey.Workbench],
  [AssetKey.Chest]: ASSET_URLS[AssetKey.Chest],
};

export function itemIconUrl(iconKey: string): string | undefined {
  return heldItem(iconKey)?.icon ?? itemIcons[iconKey] ?? (isFurnishing(iconKey) ? ASSET_URLS[iconKey as AssetKey] : undefined);
}
