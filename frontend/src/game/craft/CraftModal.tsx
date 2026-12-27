import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { itemIconUrl } from '../inventory/icons';
import type { InventoryView } from '../inventory/InventoryModal';
import type { Inventory } from '../inventory/types';
import { Tooltip } from '../ui/Tooltip';
import type { Position } from '../map/position';
import { categoryOf, visibleRecipes } from './availability';
import { isEnter, modified, useDialogFocus } from '../ui/dialogFocus';
import { craftKey } from './keyboard';
import { craftRecipe } from './api';
import { craftBlock } from './fit';
import { craftBlockMessage } from './messages';
import type { Recipe } from './types';

export type RecipeView =
  { status: 'loading' } | { status: 'error'; message: string } | { status: 'ready'; recipes: Recipe[] };

type CraftModalProps = {
  gameId: string;
  recipes: RecipeView;
  station?: Position;
  inventory: InventoryView;
  onClose: () => void;
  onInventory: (inventory: Inventory) => void;
  onRefreshInventory: () => void;
};

export function CraftModal({
  gameId,
  station,
  recipes,
  inventory,
  onClose,
  onInventory,
  onRefreshInventory,
}: CraftModalProps) {
  const dialog = useDialogFocus<HTMLElement>();
  const [selectedSlug, setSelectedSlug] = useState<string | null>(null);
  const [serverError, setServerError] = useState('');
  const [busy, setBusy] = useState(false);
  const busyRef = useRef(false);
  const listRef = useRef<HTMLDivElement>(null);

  const [filter, setFilter] = useState('Все');
  const available = recipes.status === 'ready' ? visibleRecipes(recipes.recipes, !!station) : [];
  const categories = ['Все', ...new Set(available.map(categoryOf))];
  const category = categories.includes(filter) ? filter : 'Все';
  const readyRecipes = available.filter((recipe) => category === 'Все' || categoryOf(recipe) === category);
  const selected = readyRecipes.find((recipe) => recipe.slug === selectedSlug) ?? readyRecipes[0] ?? null;
  const bag = inventory.status === 'ready' ? inventory.inventory : null;
  const counts = new Map<string, number>();
  for (const { item, quantity } of bag?.slots ?? []) {
    counts.set(item.slug, (counts.get(item.slug) ?? 0) + quantity);
  }
  const block = bag && selected ? craftBlock(bag, selected) : null;
  const disabled = busy || !selected || !bag || block !== null;
  const error =
    serverError ||
    (block ? craftBlockMessage[block] : '') ||
    (inventory.status === 'error' ? inventory.message : '');

  useLayoutEffect(() => {
    listRef.current?.querySelector<HTMLButtonElement>('[aria-selected=true]')?.focus();
  }, [category, recipes.status]);

  function selectRecipe(recipe: Recipe) {
    setSelectedSlug(recipe.slug);
    setServerError('');
  }

  useEffect(() => {
    function handle(event: KeyboardEvent) {
      if (modified(event)) return;
      if (event.code === 'Escape') {
        event.preventDefault();
        event.stopImmediatePropagation();
        onClose();
        return;
      }
      if (
        isEnter(event.code) &&
        event.target instanceof window.HTMLElement &&
        event.target.closest('.categories, .craft-close')
      )
        return;
      const index = selected ? readyRecipes.indexOf(selected) : -1;
      const action = craftKey(event.code, event.repeat, index, readyRecipes.length);
      if (action === null) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      if (action === 'create') void createSelected();
      if (typeof action === 'number') {
        selectRecipe(readyRecipes[action]);
        const row = listRef.current?.querySelectorAll<HTMLButtonElement>('[role="option"]')[action];
        row?.focus({ preventScroll: true });
        row?.scrollIntoView({ block: 'nearest' });
      }
    }
    window.addEventListener('keydown', handle, true);
    return () => window.removeEventListener('keydown', handle, true);
  });

  async function createSelected() {
    if (!selected || disabled || busyRef.current) {
      return;
    }
    busyRef.current = true;
    setServerError('');
    setBusy(true);
    const result = await craftRecipe(gameId, selected.slug, station);
    busyRef.current = false;
    setBusy(false);
    if (!result.ok) {
      setServerError(result.message);
      if (result.code === 'bag_full' || result.code === 'missing_ingredients' || result.code === 'unknown') {
        onRefreshInventory();
      }
      return;
    }
    onInventory(result.data);
  }

  return (
    <div className="modal-backdrop" onMouseDown={onClose}>
      <section
        ref={dialog}
        className="panel craft-panel"
        role="dialog"
        aria-modal="true"
        aria-labelledby="craft-title"
        onMouseDown={(event) => event.stopPropagation()}
      >
        <h2 id="craft-title">{station ? 'Крафт · Верстак' : 'Крафт'}</h2>
        {categories.length > 1 && (
          <div className="categories" role="group" aria-label="Категории">
            {categories.map((name) => (
              <button
                key={name}
                aria-pressed={name === category}
                onClick={() => {
                  setFilter(name);
                  setSelectedSlug(null);
                  setServerError('');
                  if (listRef.current) listRef.current.scrollTop = 0;
                }}
              >
                {name}
              </button>
            ))}
          </div>
        )}
        {recipes.status === 'ready' && (
          <small>{readyRecipes.length ? 'Ресурсы в рюкзаке / нужно' : 'Нет доступных рецептов'}</small>
        )}
        {recipes.status === 'loading' ? <p>Загрузка рецептов…</p> : null}
        {recipes.status === 'error' ? (
          <p className="form-error" role="alert">
            {recipes.message}
          </p>
        ) : null}
        {recipes.status === 'ready' ? (
          <div ref={listRef} className="craft-list" role="listbox" aria-label="Рецепты">
            {readyRecipes.map((recipe) => (
              <button
                key={recipe.slug}
                type="button"
                className={recipe.slug === selected?.slug ? 'craft-row is-selected' : 'craft-row'}
                data-entry=""
                tabIndex={recipe.slug === selected?.slug ? 0 : -1}
                role="option"
                aria-selected={recipe.slug === selected?.slug}
                onClick={() => selectRecipe(recipe)}
              >
                <span className="craft-ingredients">
                  {recipe.ingredients.map((ingredient) => {
                    const count = bag ? (counts.get(ingredient.slug) ?? 0) : null;
                    const icon = itemIconUrl(ingredient.iconKey);
                    return (
                      <span key={ingredient.slug} className="craft-ingredient">
                        {icon ? <img src={icon} alt="" draggable={false} /> : null}
                        <span>{ingredient.name}</span>
                        <span
                          className="craft-qty"
                          data-short={count !== null && count < ingredient.quantity}
                        >
                          {count ?? '—'} / {ingredient.quantity}
                        </span>
                      </span>
                    );
                  })}
                </span>
                <span className="craft-name">
                  {recipe.result.name}
                  {recipe.result.quantity > 1 && ` × ${recipe.result.quantity}`}
                  {recipe.requiredStation && <small>Только на верстаке</small>}
                </span>
                <Tooltip label={recipe.result.name}>
                  <RecipeResult recipe={recipe} />
                </Tooltip>
              </button>
            ))}
          </div>
        ) : null}
        <div className="craft-footer">
          <div className="actions">
            <button
              type="button"
              className="craft-create"
              disabled={disabled}
              onClick={() => void createSelected()}
            >
              Создать · Enter
            </button>
            <button className="craft-close secondary" onClick={onClose}>
              Закрыть
            </button>
          </div>
          {error ? (
            <p className="form-error" role="alert">
              {error}
            </p>
          ) : null}
        </div>
      </section>
    </div>
  );
}

function RecipeResult({ recipe }: { recipe: Recipe }) {
  const icon = itemIconUrl(recipe.result.iconKey);
  if (!icon) {
    return <span className="craft-result">{recipe.result.name}</span>;
  }
  return <img className="craft-result" src={icon} alt="" draggable={false} />;
}
