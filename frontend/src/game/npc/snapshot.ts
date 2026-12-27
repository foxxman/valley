const rabbitStates = ['idle', 'wander', 'graze', 'alert', 'flee', 'cautious', 'return'] as const;
const humanStates = ['idle', 'walk', 'swim'] as const;
const directions = ['up', 'down', 'left', 'right'] as const;
export type Point = { x: number; y: number };
export type Npc = Point & {
  id: string;
  facing: typeof directions[number];
  target?: Point;
} & (
  | { kind: 'rabbit'; state: typeof rabbitStates[number] }
  | { kind: 'human'; behavior?: 'wanderer'; state: typeof humanStates[number] }
);

function validState(npc: Npc): boolean {
  if (npc.kind === 'rabbit') return rabbitStates.includes(npc.state);
  return npc.kind === 'human' && humanStates.includes(npc.state) &&
    (npc.behavior === undefined || npc.behavior === 'wanderer');
}

function isPoint(p: Point): boolean {
  return !!p && Number.isFinite(p.x) && Number.isFinite(p.y);
}

/** Full replacement. Dropping malformed entries individually could despawn live NPCs. */
export function readNpcSnapshot(payload: unknown): { tick: number; npcs: Npc[] } | null {
  const packet = payload as { tick: number; npcs: Npc[] } | null;
  if (!packet || !Number.isSafeInteger(packet.tick) || packet.tick < 0 || !Array.isArray(packet.npcs)) return null;
  const ids = new Set<string>();
  for (const npc of packet.npcs) {
    if (!isPoint(npc) || typeof npc.id !== 'string' || !npc.id || ids.has(npc.id) ||
        !directions.includes(npc.facing) || !validState(npc) ||
        (npc.target !== undefined && !isPoint(npc.target))) return null;
    ids.add(npc.id);
  }
  return packet;
}
