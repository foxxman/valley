import type { Vitals } from './vitals';

import { StatIcon, type Stat } from './StatIcon';

export function Meter({
  label,
  value,
  color,
  cap = 100,
}: {
  label: Stat;
  value: number;
  color: string;
  cap?: number;
}) {
  return (
    <div className="vitals-meter">
      <StatIcon label={label} color={color} />
      <span
        className="vitals-track"
        role="meter"
        aria-label={label}
        aria-valuenow={Math.round(value)}
        aria-valuemin={0}
        aria-valuemax={cap}
      >
        <span style={{ width: cap + '%' }} />
        <b style={{ width: value + '%', backgroundColor: color }} />
      </span>
      <strong>
        {Math.round(value)}
        {cap < 100 && '/' + cap}
      </strong>
    </div>
  );
}

export function VitalsHud({ v, act }: { v: Vitals; act: (kind: string) => void }) {
  const resting = v.rest.kind;
  const sitting = ['sit', 'campfire', 'chair'].includes(resting);
  return (
    <section className="vitals-hud" aria-label="Состояние персонажа">
      <Meter label="Здоровье" color="#ef7162" value={v.health} />
      <Meter label="Силы" color="#8dcc64" value={v.stamina} cap={v.max} />
      <Meter label="Сытость" color="#ffc052" value={v.food} />
      <Meter label="Усталость" color="#b8a0ff" value={v.fatigue} />
      {v.remaining > 0 && (
        <div>
          Бодрость −{Math.round(v.bonus * 100)}% · {Math.ceil(v.remaining / 60)} мин
        </div>
      )}
      {resting ? (
        <>
          <div>
            {sitting ? 'Отдых' : 'Сон'} · {v.seconds ? v.seconds + ' с' : 'Усталость на минимуме'}
          </div>
          {resting !== 'sit' && resting !== 'sleep' && <div>Комфорт {v.rest.comfort}/100</div>}
          <button type="button" onClick={() => act('wake')}>
            E · Встать
          </button>
        </>
      ) : (
        <div className="actions">
          <button type="button" onClick={() => act('sit')}>
            C · Сесть
          </button>
          <button type="button" onClick={() => act('sleep')}>
            Z · Спать
          </button>
        </div>
      )}
    </section>
  );
}
