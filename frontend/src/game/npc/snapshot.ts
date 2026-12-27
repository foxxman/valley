const rabbitStates = ['idle', 'wander', 'graze', 'alert', 'flee', 'cautious', 'return'] as const;
const directions = ['up', 'down', 'left', 'right'] as const;
export type Point = { x: number; y: number };
export type Npc = Point & {
  id: string;
  kind: 'rabbit';
  facing: typeof directions[number];
  state: typeof rabbitStates[number];
  target?: Point;
};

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
        npc.kind !== 'rabbit' || !directions.includes(npc.facing) || !rabbitStates.includes(npc.state) ||
        (npc.target !== undefined && !isPoint(npc.target))) return null;
    ids.add(npc.id);
  }
  return packet;
}
