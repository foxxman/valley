import { AssetKey } from '../assets';

/** Проходимые оверлеи (не деревья). Кувшинки — на воде, остальное — на траве. */
export const FloraKind = {
  Flower0: 'flower-0',
  Flower1: 'flower-1',
  Flower2: 'flower-2',
  Flower3: 'flower-3',
  Lily: 'lily',
  Grass1: 'grass-1',
  Tilled: 'tilled',
  Stubble: 'stubble',
  WildWheat: 'wild-wheat',
  WheatCut: 'wheat-cut',
  WheatSown: 'wheat-sown',
  WheatSprout: 'wheat-sprout',
  WheatHeading: 'wheat-heading',
  WheatRipe: 'wheat-ripe',
  BerryBush: 'berry-bush',
} as const;

export type FloraKind = (typeof FloraKind)[keyof typeof FloraKind];

export const FLOWER_KINDS: readonly FloraKind[] = [
  FloraKind.Flower0,
  FloraKind.Flower1,
  FloraKind.Flower2,
  FloraKind.Flower3,
];

export const GRASS_KINDS: readonly FloraKind[] = [FloraKind.Grass1];

export const LILY_KINDS: readonly FloraKind[] = [FloraKind.Lily];

export const FLORA_ASSET: Record<FloraKind, AssetKey> = {
  [FloraKind.Flower0]: AssetKey.Flower0,
  [FloraKind.Flower1]: AssetKey.Flower1,
  [FloraKind.Flower2]: AssetKey.Flower2,
  [FloraKind.Flower3]: AssetKey.Flower3,
  [FloraKind.Lily]: AssetKey.Lily,
  [FloraKind.Tilled]: AssetKey.Tilled,
  [FloraKind.Stubble]: AssetKey.Stubble,
  [FloraKind.WildWheat]: AssetKey.WildWheat,
  [FloraKind.WheatCut]: AssetKey.WheatCut,
  [FloraKind.WheatSown]: AssetKey.WheatSown,
  [FloraKind.WheatSprout]: AssetKey.WheatSprout,
  [FloraKind.WheatHeading]: AssetKey.WheatHeading,
  [FloraKind.WheatRipe]: AssetKey.WheatRipe,
  [FloraKind.BerryBush]: AssetKey.BerryBush,
  [FloraKind.Grass1]: AssetKey.GrassTuft1,
};

export function wildBerries(flora:FloraKind|null|undefined,x:number,y:number) {
  return flora===FloraKind.Grass1 && (x+2*y)%3===0;
}
