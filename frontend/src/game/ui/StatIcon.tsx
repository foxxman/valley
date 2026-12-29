import { useId } from 'react';

// Original 16px silhouettes. Keep the meter name and numeric value accessible.
const shapes = {
  Здоровье: 'M2 3h4v1h1v1h2V4h1V3h4v1h1v6h-2v2h-2v2H9v1H7v-1H5v-2H3v-2H1V4h1z',
  Силы: 'M8 1h6l-5 6h4l-9 9 2-6H2z',
  Сытость: 'M7 2h5v1h2v2h1v5h-2v2H8v-1H6l-2 2v2H1v-3h2v-2l2-2V4h2z',
  Усталость: 'M6 1h4v1H7v3h1v2h2v2h4V7h1v4h-1v2h-2v1H5v-1H3v-2H2V5h1V3h3z',
};
export type Stat = keyof typeof shapes;
export function StatIcon({ label, color, details }: { label: Stat; color: string; details?: string }) {
  const id = useId();
  return (
    <span className="stat-icon" tabIndex={0} aria-label={label} aria-describedby={details ? id : undefined}>
      <svg viewBox="0 0 16 16" width="20" height="20" shapeRendering="crispEdges" aria-hidden="true">
        <path d={shapes[label]} fill={color} />
        <path
          d={
            label === 'Силы'
              ? 'M9 2h3v1H9z'
              : label === 'Усталость'
                ? 'M12 1h1v1h1v1h-1v1h-1V3h-1V2h1z'
                : label === 'Сытость'
                  ? 'M8 4h3v1H9v2H8z'
                  : 'M3 5h3v1H4v2H3z'
          }
          fill="#fff7d6"
        />
      </svg>
      <span role="tooltip">{label}{details && <span id={id}>{details}</span>}</span>
    </span>
  );
}
