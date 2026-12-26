import type Phaser from 'phaser';
import type { Position } from '../map/position';
import { interactionMapChanged } from './rules';

type InteractionMap = {
  featureAt(x: number, y: number): string | null;
  rubbleAt(x: number, y: number): string | null;
};

// Both a full snapshot and a live batch can invalidate a menu. Only inspect
// the resulting state, so an intermediate patch doesn't close a valid menu.
export function watchInteractions(
  events: Phaser.Events.EventEmitter,
  station: Position | undefined,
  chests: Position[],
  closeStation: () => void,
  closeStorage: () => void,
) {
  const validate = (world: InteractionMap) => {
    const usable = ({ x, y }: Position, kind: 'workbench' | 'chest') =>
      !world.rubbleAt(x, y) && world.featureAt(x, y) === kind;
    if (station && !usable(station, 'workbench')) closeStation();
    if (chests.some(c => !usable(c, 'chest'))) closeStorage();
  };
  events.on(interactionMapChanged, validate);
  return () => { events.off(interactionMapChanged, validate); };
}
