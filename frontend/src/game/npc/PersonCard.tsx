import { useEffect } from 'react';
import { useDialogFocus } from '../ui/dialogFocus';
import { Meter } from '../ui/VitalsHud';
import type { Human } from './snapshot';

export function PersonCard({
  npc,
  close,
  invite,
  exchange,
  wishes,
  goods,
}: {
  exchange: () => void;
  wishes: string;
  goods: string;
  npc: Human;
  close: () => void;
  invite: () => void;
}) {
  const root = useDialogFocus<HTMLDivElement>();
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.code === 'Escape') {
        e.preventDefault();
        close();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [close]);
  const p = npc.person!;
  return (
    <div
      className="modal-backdrop"
      onClick={(e) => {
        if (e.target === e.currentTarget) close();
      }}
    >
      <div
        className="panel person-card"
        ref={root}
        role="dialog"
        aria-modal="true"
        aria-labelledby="human-name"
      >
        <h2 id="human-name">
          {p.name} · {npc.behavior === 'resident' ? 'Житель' : 'Странник'}
        </h2>
        <strong>{p.task}</strong>
        <div className="person-stats">
          <Meter label="Здоровье" value={p.health} color="#ef7162" />
          <Meter label="Силы" value={p.stamina} cap={p.max} color="#8dcc64" />
          <Meter label="Сытость" value={p.food} color="#ffc052" />
          <Meter label="Усталость" value={p.fatigue} color="#b8a0ff" />
        </div>
        <p>{wishes}</p>
        <p>Предлагает · {goods}</p>
        <span>{p.hasHome ? 'Есть место для дома' : 'Без дома'}</span>
        {npc.behavior === 'wanderer' && (
          <small>Для заселения нужна ваша свободная кровать под крышей в радиусе 12 клеток.</small>
        )}
        <div className="actions">
          <button type="button" className="primary" onClick={exchange}>
            Обмен или подарок
          </button>
          {npc.behavior === 'wanderer' && (
            <button type="button" onClick={invite}>
              Предложить жильё
            </button>
          )}
          <button type="button" data-entry className="secondary" onClick={close}>
            Закрыть · Esc
          </button>
        </div>
      </div>
    </div>
  );
}
