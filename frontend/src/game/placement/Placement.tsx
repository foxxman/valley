import { footprintSize } from '../world/yard';
import { isEnter, modified, useDialogFocus } from '../ui/dialogFocus';
import { RoofPreview, roofStatus } from '../roof/Preview';
import { footprint } from '../map/footprint';
import { type RoofPlan } from '../roof/plan';
import { useEffect, useRef, useState } from 'react';
import type Phaser from 'phaser';
import type { InventorySlot } from '../inventory/types';
import { buildingUrl } from '../assets';
import { buildingFrame, isBuildingItem } from '../world/features';
import { itemIconUrl } from '../inventory/icons';
import { placeItem, type Gathered } from '../map/api';
import { moveIndex, placementBridge, placementChanged, side, type placementCells } from './rules';

export type PlacementBridge = {
  refresh: () => void;
  syncPosition: () => Promise<boolean>;
  plan: (x: number, y: number) => RoofPlan;
  mask: (x: number, y: number) => number;
  read: (kind: string) => {
    cells: ReturnType<typeof placementCells>;
    left: number;
    top: number;
    size: number;
  };
  apply: (result: Gathered) => void;
};

type Props = { game: Phaser.Game; gameId: string; slot: InventorySlot; available?: number; close: () => void };

export function Placement({ game, gameId, slot, available = slot.quantity, close }: Props) {
  const dialog = useDialogFocus<HTMLDivElement>();
  const bridge: PlacementBridge = game.registry.get(placementBridge);
  const slug = slot.item.slug;
  const area = footprintSize(slug);
  const preview = slug === 'wheat-sheaf' ? '/assets/items/stook-fresh1.png' : itemIconUrl(slot.item.iconKey);
  const deck = slug === 'wood-bridge';
  const building = isBuildingItem(slug) || deck;
  const roof = slug === 'roof-tile';
  const post = slug === 'wood-post';
  const [vertical, setVertical] = useState(false);
  const [remaining, setRemaining] = useState(slot.quantity);
  const kind = vertical ? slug + '-v' : slug;
  const [board, setBoard] = useState(() => bridge.read(kind));
  const [selected, select] = useState(() => {
    const below = Math.floor(board.cells.length / 2) + side;
    if (roof && board.cells[below - side].free) return below - side;
    return board.cells[below].free ? below : Math.max(0, board.cells.findIndex(c => c.free));
  });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const alive = useRef(true);
  const target = board.cells[selected];
  const plan = roof && target.free ? bridge.plan(target.x, target.y) : null;
  const span = target.free ? target.span : undefined;
  const bridgePlan = span ? footprint(target, span) : undefined;
  const allowed = target.free && (!span || span.length <= available) && (!plan || (!plan.error && available >= plan.cells.length));

  const hint = area && !target.free ? slug === 'threshing-floor' ? 'Нужен деревянный пол 2×2' : 'Освободите место на земле' :
    slug === 'wheat-sheaf' ? 'Суслон · до 6 снопов · 8 минут' : deck ? !span ? 'Между опорами до двух клеток · R — повернуть'
    : available < span.length ? 'Не хватает секций моста'
    : 'Секций на пролёт — ' + span.length + ' · R — повернуть'
    : target.waterPost ? 'Опора моста · сверху нужна секция настила' : plan ? roofStatus(plan, available) : target.free
    ? 'WASD — идти · Стрелки или мышь — выбрать клетку'
    : slug === 'wood-door' ? 'Нужен проём между двумя стенами' : 'Клетка занята';
  const tall = post || slug === 'wood-wall' || slug === 'wood-door';
  const previewClass = kind === 'wood-door-v' ? 'tall side-door' : tall ? 'tall' : '';

  useEffect(() => {
    alive.current = true;
    const refresh = () => setBoard(bridge.read(kind));
    game.events.on(placementChanged, refresh);
    game.scale.on('resize', refresh);
    refresh();
    return () => {
      alive.current = false;
      game.events.off(placementChanged, refresh);
      game.scale.off('resize', refresh);
    };
  }, [game, bridge, kind]);

  useEffect(() => {
    dialog.current?.querySelector<HTMLButtonElement>('[aria-pressed=true]')?.focus({preventScroll:true});
  }, [dialog, selected]);

  function choose(index: number) {
    if (pending.current) return;
    select(index);
    setError('');
  }

  function rotate() {
    if (pending.current || !building) return;
    setVertical(!vertical);
    setBoard(bridge.read(vertical ? slug : slug + '-v'));
    setError('');
  }

  async function confirm() {
    if (pending.current || !allowed) return;
    const current = bridge.read(kind);
    setBoard(current);
    const cell = current.cells[selected];
    if (!cell.free) return;
    if ((plan || deck) && (target.x !== cell.x || target.y !== cell.y)) {
      setError('Проверьте новое положение');
      return;
    }
    const roofPlan = plan ? footprint(cell, plan.cells) : undefined;
    pending.current = true;
    setBusy(true);
    setError('');
    try {
      const synced = await bridge.syncPosition();
      if (!alive.current) return;
      const fresh = bridge.read(kind);
      setBoard(fresh);
      if (!synced) {
        setError('Нет связи с сервером. Попробуйте ещё раз');
        return;
      }
      // Keep the world coordinates selected at keydown, even if WASD is held.
      const available = fresh.cells.find(c => c.x === cell.x && c.y === cell.y);
      if (!available?.free) {
        setError(available ? 'Клетка уже занята' : 'Клетка за пределами сетки');
        return;
      }
      if (plan) {
        const preview = bridge.plan(cell.x, cell.y);
        if (preview.error || footprint(cell, preview.cells) !== roofPlan) {
          setError('Комната изменилась. Проверьте форму и стоимость крыши');
          return;
        }
      }
      if (deck && (!available.span || footprint(cell, available.span) !== bridgePlan)) {
        setError('Опоры изменились. Проверьте пролёт');
        return;
      }
      const result = await placeItem(gameId, { x: cell.x, y: cell.y, slot: slot.index, kind, roofPlan, bridgePlan });
      if (!alive.current) return;
      if (!result.ok) {
        if (['unknown', 'roof_changed', 'missing_item', 'roof_materials'].includes(result.code)) bridge.refresh();
        setError(result.code === 'unknown' ? 'Нет ответа. Обновляем карту и рюкзак' : result.message);
        return;
      }
      bridge.apply(result.data);
      const stack = result.data.slots?.find(s => s.index === slot.index && s.item.slug === slug);
      if (!stack || (!building && !post)) {
        close();
        return;
      }
      setRemaining(stack.quantity);
      const next = bridge.read(kind);
      setBoard(next);
      if (!next.cells[selected].free) {
        const index = next.cells.findIndex((c, i) => i > selected && c.free);
        if (index >= 0) select(index);
      }
    } finally {
      pending.current = false;
      if (alive.current) setBusy(false);
    }
  }

  useEffect(() => {
    function handle(event: KeyboardEvent) {
      if (modified(event)) return;
      const code = event.code;
      if (isEnter(code) && event.target instanceof window.HTMLElement && event.target.closest('.placement-hud')) return;
      if (code.startsWith('Arrow')) {
        const next = moveIndex(selected, code, board.cells.length, side);
        choose(next);
      } else if (code === 'KeyR' && building) {
        if (!event.repeat) rotate();
      } else if (code === 'Escape') {
        if (!pending.current) close();
      } else if (code === 'KeyE' || isEnter(code)) {
        if (!event.repeat) void confirm();
      } else return;
      event.preventDefault();
      event.stopImmediatePropagation();
    }
    window.addEventListener('keydown', handle, true);
    return () => window.removeEventListener('keydown', handle, true);
  });

  return (
    <div ref={dialog} className="placement" aria-modal="true" role="dialog" aria-label={`Размещение · ${slot.item.name}`}>
      {plan && <RoofPreview plan={plan} left={board.left - board.cells[0].x * board.size}
        top={board.top - board.cells[0].y * board.size} size={board.size} />}
      <div className={roof ? 'placement-grid roof-grid' : 'placement-grid'} style={{ left: board.left, top: board.top,
        gridTemplateColumns: `repeat(${side}, ${board.size}px)`, gridAutoRows: board.size }}>
        {board.cells.map(({ x, y, free }, i) =>
          <button type="button" key={i} aria-label={`${x}, ${y} · ${free ? 'свободно' : 'занято'}`}
            tabIndex={selected === i ? 0 : -1} aria-pressed={selected === i} className={free ? 'free' : 'blocked'}
            onClick={() => choose(i)}>
            {span?.filter(p => p.x === x && p.y === y).map(p =>
              <img key={p.frame} src={buildingUrl(p.frame)} alt="" />)}
            {area && target.free && x>=target.x && x<target.x+area.width && y>=target.y && y<target.y+area.height &&
              <img style={{width:'100%',height:'100%',objectFit:'fill',objectPosition:'center',
                clipPath:'inset(0)',backgroundImage:'url('+preview+')',
                backgroundSize:area.width*100+'% '+area.height*100+'%',
                backgroundPosition:(x-target.x)*100+'% '+(y-target.y)*100+'%'}} alt="" />}
            {!area && !deck && selected === i && free && <img className={target.waterPost ? '' : previewClass}
              src={target.waterPost ? buildingUrl('bridge/32') : building ? buildingUrl(buildingFrame(kind, bridge.mask(x, y))) : itemIconUrl(slot.item.iconKey)} alt="" />}
            {!(area && target.free && x>=target.x && x<target.x+area.width && y>=target.y && y<target.y+area.height) && !free && i !== Math.floor(board.cells.length / 2) && '×'}
          </button>)}
      </div>
      <div className="placement-hud">
        <strong>{plan ? `Черепица · в рюкзаке ${available}${!plan.error || plan.error === 'roof_unsupported' ? ' · нужно ' + plan.cells.length : ''}` :
          `${slot.item.name} × ${remaining} · ${target.x}, ${target.y}`}</strong>
        <span role="status">{busy ? 'Установка…' : error || hint}</span>
        <div className="actions">
          {building && <button type="button" disabled={busy} onClick={rotate}>
            {vertical ? '↕' : '↔'} Повернуть · R
          </button>}
          <button type="button" disabled={busy || !allowed} onClick={confirm}>{roof ? 'Накрыть комнату' : 'Разместить'} · E</button>
          <button type="button" disabled={busy} onClick={close}>Отмена · Esc</button>
        </div>
      </div>
    </div>
  );
}
