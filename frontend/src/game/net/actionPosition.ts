import type { Position } from '../map/position';
import type { GameChannel } from './channel';

// A WS position and a subsequent HTTP action travel over different
// connections. Do not trust the old target if the player has left its tile.
export async function confirmActionPosition(
  channel: Pick<GameChannel, 'syncPosition'>,
  player: Position,
  size: number,
): Promise<'confirmed' | 'moved' | 'unavailable'> {
  const {x, y} = player;
  if (!await channel.syncPosition(x, y)) return 'unavailable';
  if (Math.floor(x / size) !== Math.floor(player.x / size) ||
      Math.floor(y / size) !== Math.floor(player.y / size)) return 'moved';
  return 'confirmed';
}
