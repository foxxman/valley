import { useEffect, useState } from 'react';
import { GameSettings } from '../../games/GameSettings';
import type { Game } from '../../games/types';
import type { RecipeView } from '../craft/CraftModal';
import { Guide } from '../guide/Guide';
import { modified, useDialogFocus } from './dialogFocus';

type MenuProps = {
  game: Game;
  recipes: RecipeView;
  onRenamed: (game: Game) => void;
  resume: () => void;
  exit: () => void;
};

export function GameMenu({ game, recipes, onRenamed, resume, exit }: MenuProps) {
  const [page, setPage] = useState<'guide' | 'settings' | null>(null);
  const [returnTo, setReturnTo] = useState(page);
  const dialog = useDialogFocus<HTMLElement>(!page);

  function back() {
    if (!page) return resume();
    setReturnTo(page);
    setPage(null);
  }

  useEffect(() => {
    // The guide handles Escape itself, including clearing its search first.
    if (page === 'guide') return;
    function handle(event: KeyboardEvent) {
      if (modified(event) || event.defaultPrevented) return;
      if (event.code === 'Escape') {
        event.preventDefault();
        event.stopImmediatePropagation();
        if (!event.repeat) back();
        return;
      }
      if (page || !dialog.current) return;
      if (event.code === 'KeyJ') {
        event.preventDefault();
        if (!event.repeat) setPage('guide');
        return;
      }
      if (event.code !== 'ArrowDown' && event.code !== 'ArrowUp') return;
      event.preventDefault();
      event.stopImmediatePropagation();
      const buttons = Array.from(dialog.current.querySelectorAll('button'));
      const current = buttons.findIndex(button => button === document.activeElement);
      const step = event.code === 'ArrowDown' ? 1 : -1;
      buttons[(current + step + buttons.length) % buttons.length].focus();
    }
    window.addEventListener('keydown', handle, true);
    return () => window.removeEventListener('keydown', handle, true);
  });

  if (page === 'guide') return <Guide recipes={recipes} close={back} />;
  return <div className="modal-backdrop" onMouseDown={e => {
    if (e.target === e.currentTarget) {
      e.preventDefault();
      back();
    }
  }}>
    {page === 'settings' ? <GameSettings game={game} onRenamed={onRenamed} close={back} /> :
      <section ref={dialog} className="panel game-menu" role="dialog" aria-modal="true" aria-labelledby="game-menu-title">
        <h2 id="game-menu-title">Меню игры</h2>
        <div className="menu">
          <button type="button" onClick={resume}>Продолжить</button>
          <button type="button" data-entry={returnTo === 'guide' || undefined}
            aria-keyshortcuts="J" onClick={() => setPage('guide')}>Журнал</button>
          <button type="button" data-entry={returnTo === 'settings' || undefined}
            onClick={() => setPage('settings')}>Настройки игры</button>
          <button type="button" className="danger" onClick={exit}>Выйти в лобби</button>
        </div>
        <small>↑ ↓ — выбор · Enter — открыть · Esc — назад</small>
      </section>}
  </div>;
}
