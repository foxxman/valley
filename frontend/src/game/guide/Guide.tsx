import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import type { RecipeView } from '../craft/CraftModal';
import { itemIconUrl } from '../inventory/icons';
import { isEnter, useDialogFocus } from '../ui/dialogFocus';
import { catalog, searchIndex, type Article } from './catalog';
import { controls } from './notes';

function Icon({page}: {page: Article}) {
  const url = itemIconUrl(page.part?.iconKey ?? page.id);
  return url ? <img src={url} alt="" /> : null;
}

export function Guide({recipes, close}: {recipes: RecipeView; close(): void}) {
  const dialog = useDialogFocus<HTMLElement>();
  const input = useRef<HTMLInputElement>(null);
  const article = useRef<HTMLElement>(null);
  const list = useRef<HTMLElement>(null);
  const pages = useMemo(() => catalog(recipes.status === 'ready' ? recipes.recipes : []), [recipes]);
  const search = useMemo(() => searchIndex(pages), [pages]);
  const [history, setHistory] = useState(['controls']);
  const [position, setPosition] = useState(0);
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState(0);
  const current = pages.get(history[position]) ?? pages.get('controls')!;
  const all = [...pages.values()];
  const groups = [...new Set(all.map(page => page.group))];
  const searching = !!query.trim();
  const rows = searching ? search(query) : all.filter(page => page.group === current.group);
  const selected = searching ? Math.min(cursor, rows.length - 1) : rows.indexOf(current);

  useLayoutEffect(() => {
    list.current?.querySelector('[aria-pressed=true]')?.scrollIntoView({block:'nearest'});
  }, [selected, query, current]);
  useLayoutEffect(() => {
    if (article.current) article.current.scrollTop = 0;
  }, [current]);

  function read(id: string, focus = true) {
    setQuery('');
    if (article.current) article.current.scrollTop = 0;
    if (id !== current.id) {
      setHistory([...history.slice(0, position + 1), id]);
      setPosition(position + 1);
    }
    if (focus) article.current?.focus();
  }
  function move(delta: number) {
    setQuery('');
    setPosition(Math.max(0, Math.min(history.length - 1, position + delta)));
    article.current?.focus();
  }
  function links(ids: string[], title: string) {
    return ids.length > 0 && <><h4>{title}</h4><div className="guide-links">
      {ids.map(id => {
        const page = pages.get(id)!;
        return <button type="button" key={id} onClick={() => read(id)}><Icon page={page}/>{page.title}</button>;
      })}
    </div></>;
  }

  return <div className="modal-backdrop" onMouseDown={close}>
    <section className="panel guide" ref={dialog} role="dialog" aria-modal="true" aria-labelledby="guide-title"
      onMouseDown={e => e.stopPropagation()} onKeyDown={e => {
        e.stopPropagation();
        if (e.nativeEvent.isComposing) return;
        if ((e.ctrlKey || e.metaKey) && e.code === 'KeyF') {
          e.preventDefault();
          input.current?.select();
        } else if (e.altKey && ['ArrowLeft','ArrowRight'].includes(e.code)) {
          e.preventDefault();
          move(e.code === 'ArrowLeft' ? -1 : 1);
        } else if (!e.ctrlKey && !e.metaKey && !e.altKey) {
          if (e.code === 'Escape' && !e.repeat) {
            e.preventDefault();
            if (query) { setQuery(''); input.current?.focus(); }
            else close();
          } else if (e.code === 'Slash' && e.target !== input.current) {
            e.preventDefault();
            input.current?.focus();
          } else if (e.target === input.current || list.current?.contains(e.target as Node)) {
            if (e.code === 'ArrowDown' || e.code === 'ArrowUp') {
              e.preventDefault();
              const next = selected + (e.code === 'ArrowDown' ? 1 : -1);
              if (!rows[next]) return;
              if (searching) setCursor(next);
              else read(rows[next].id, false);
              if (e.target !== input.current) list.current?.querySelectorAll('button')[next]?.focus();
            } else if (isEnter(e.code) && e.target === input.current && rows[selected]) {
              e.preventDefault();
              read(rows[selected].id);
            }
          }
        }
      }}>
      <header>
        <h2 id="guide-title">Полевой журнал</h2>
        <button type="button" disabled={!position} onClick={() => move(-1)} aria-label="Назад" title="Alt+←">←</button>
        <button type="button" disabled={position === history.length - 1} onClick={() => move(1)} aria-label="Вперёд" title="Alt+→">→</button>
        <button type="button" className="secondary" onClick={close} aria-label="Закрыть журнал" title="Esc">×</button>
      </header>
      <div className="guide-body">
        <aside>
          <input ref={input} data-entry type="search" value={query} placeholder="Найти в журнале…" aria-label="Поиск по журналу"
            maxLength={100} onChange={e => { setQuery(e.target.value); setCursor(0); }} />
          {searching ? <small role="status">{rows.length ? 'Найдено '+rows.length+' · ↑ ↓ и Enter' : 'Ничего не найдено · Esc для сброса'}</small> :
            <select aria-label="Раздел" value={current.group} onChange={e => read(all.find(p => p.group === e.target.value)!.id, false)}>
              {groups.map(group => <option key={group}>{group}</option>)}
            </select>}
          <nav ref={list} aria-label="Статьи">
            {rows.map((page,i) => <button type="button" key={page.id} aria-pressed={selected === i}
              tabIndex={selected === i ? 0 : -1} onClick={() => read(page.id)}>
              <Icon page={page}/><span>{page.title}{searching && <small>{page.group}</small>}</span>
            </button>)}
          </nav>
        </aside>
        <article ref={article} tabIndex={0} aria-labelledby="guide-page">
          <small>{current.group}</small>
          <h3 id="guide-page"><Icon page={current}/>{current.title}</h3>
          <p>{current.body}</p>
          {current.id === 'controls' && <dl>{controls.map(([keys,text]) =>
            <div key={keys}><dt>{keys}</dt><dd>{text}</dd></div>)}</dl>}
          {current.part && <p className="guide-stat">В стопке до {current.part.maxStack} шт.</p>}
          {current.recipes.map(r => <div key={r.slug}>
            <h4>Рецепт · {r.result.quantity} шт.</h4>
            <p>{r.requiredStation ? 'Нужен верстак' : 'Вручную или на верстаке'}</p>
            <div className="guide-links">{r.ingredients.map(p =>
              <button type="button" key={p.slug} onClick={() => read(p.slug)}>
                <Icon page={pages.get(p.slug)!}/>{p.name} × {p.quantity}
              </button>)}</div>
          </div>)}
          {links(current.uses, 'Используется для изготовления')}
          {links(current.links.filter(id => !current.recipes.some(r => r.ingredients.some(p => p.slug === id)) && !current.uses.includes(id)), 'См. также')}
          {recipes.status === 'loading' && <p role="status">Загрузка рецептов…</p>}
          {recipes.status === 'error' && <p role="alert">Рецепты недоступны. {recipes.message}</p>}
          {recipes.status === 'ready' && !recipes.recipes.length && <p>Список рецептов пуст.</p>}
        </article>
      </div>
    </section>
  </div>;
}
