import { isFurnishing } from '../world/features';
import type { Recipe } from './types';

export function visibleRecipes(recipes: Recipe[], atWorkbench: boolean) {
  return recipes.filter(recipe => !recipe.requiredStation ||
    (atWorkbench && recipe.requiredStation === 'workbench'));
}

export function categoryOf(recipe: Recipe) {
  if (isFurnishing(recipe.result.slug)) return 'Обустройство';
  switch (recipe.result.slug) {
    case 'drying-rack':
    case 'threshing-floor':
    case 'workbench':
    case 'torch':
    case 'chest':
      return 'Обустройство';
    case 'flail':
    case 'wood-hoe':
    case 'stone-hoe':
    case 'stone-sickle':
    case 'stone-shovel':
    case 'wood-axe':
    case 'wood-pickaxe':
    case 'stone-axe':
    case 'stone-pickaxe':
      return 'Инструменты';
    case 'wood-wall':
    case 'wood-floor':
    case 'wood-door':
    case 'wood-post':
    case 'wood-bridge':
    case 'roof-tile':
      return 'Строительство';
    default:
      return 'Прочее';
  }
}
