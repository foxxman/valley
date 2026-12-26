import type { RoofPlan } from './plan';
import { mapErrorMessage } from '../map/messages';

export function roofStatus(plan: RoofPlan, available: number) {
  if (plan.error) return mapErrorMessage[plan.error];
  if (available < plan.cells.length) return mapErrorMessage.roof_materials;
  return 'Крыша накроет всю комнату';
}

type Props = { plan: RoofPlan; left: number; top: number; size: number };

// The selected cell must be within reach. The whole footprint may extend past the grid.
export function RoofPreview({plan, left, top, size}: Props) {
  if (plan.error && plan.error !== 'roof_unsupported') return null;
  const unsupported = new Set(plan.unsupported.map(c => c.x + ',' + c.y));
  return <div className="roof-preview" aria-hidden="true">
    {plan.cells.map(({x,y}) => {
      const id = x + ',' + y;
      return <i key={id} className={unsupported.has(id) ? 'unsupported' : ''}
        style={{left:left + x * size, top:top + y * size, width:size, height:size}} />;
    })}
  </div>;
}
