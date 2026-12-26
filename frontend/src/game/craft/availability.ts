import type { Recipe } from './types';

export function visibleRecipes(recipes: Recipe[], atWorkbench: boolean) {
  return recipes.filter(recipe => !recipe.requiredStation ||
    (atWorkbench && recipe.requiredStation === 'workbench'));
}
