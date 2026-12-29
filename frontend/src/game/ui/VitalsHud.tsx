import type { Vitals } from './vitals';

import { StatIcon, type Stat } from './StatIcon';

export function Meter({
  label,
  value,
  color,
  cap = 100,
  details,
}: {
  label: Stat;
  value: number;
  color: string;
  cap?: number;
  details?: string;
}) {
  return (
    <div className="vitals-meter">
      <StatIcon label={label} color={color} details={details} />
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

function restDetails(v: Vitals) {
  const kind = v.rest.kind;
  const lines: string[] = [];
  if (kind) {
    const state = ['sit', 'campfire', 'chair'].includes(kind) ? 'Отдых' : 'Сон';
    lines.push(state + ' · ' + (v.seconds ? v.seconds + ' с' : 'Усталость на минимуме'));
    if (kind !== 'sit' && kind !== 'sleep') lines.push(`Комфорт ${v.rest.comfort}/100`);
  }
  if (v.remaining > 0) {
    lines.push(`Бодрость −${Math.round(v.bonus * 100)}% · ${Math.ceil(v.remaining / 60)} мин`);
  }
  return lines.join('\n');
}

export function VitalsHud({ v }: { v: Vitals }) {
  return (
    <section className="vitals-hud" aria-label="Состояние персонажа">
      <Meter label="Здоровье" color="#ef7162" value={v.health} />
      <Meter label="Силы" color="#8dcc64" value={v.stamina} cap={v.max} />
      <Meter label="Сытость" color="#ffc052" value={v.food} />
      <Meter label="Усталость" color="#b8a0ff" value={v.fatigue} details={restDetails(v)} />
    </section>
  );
}
