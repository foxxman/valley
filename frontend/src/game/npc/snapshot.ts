const rabbitStates = ['idle', 'wander', 'graze', 'alert', 'flee', 'cautious', 'return'] as const;
const humanStates = ['idle', 'walk', 'swim'] as const;
const directions = ['up', 'down', 'left', 'right'] as const;
export type Point = { x: number; y: number };
export type Profile = {
  name: string;
  task: string;
  color: number;
  hand: string;
  health: number;
  stamina: number;
  max: number;
  fatigue: number;
  food: number;
  wood: number;
  stone: number;
  hasHome: boolean;
  rest: string;
  x: number;
  y: number;
};
export type Human = Extract<Npc, { kind: 'human' }>;
export type Npc = Point & {
  id: string;
  facing: (typeof directions)[number];
  target?: Point;
} & (
    | { kind: 'rabbit'; state: (typeof rabbitStates)[number] }
    | {
        kind: 'human';
        behavior?: 'wanderer' | 'resident';
        person?: Profile;
        state: (typeof humanStates)[number];
      }
  );

function validState(npc: Npc): boolean {
  if (npc.kind === 'rabbit') return rabbitStates.includes(npc.state);
  return (
    npc.kind === 'human' &&
    humanStates.includes(npc.state) &&
    (npc.behavior === undefined || npc.behavior === 'wanderer' || npc.behavior === 'resident') &&
    (npc.person === undefined || validProfile(npc.person))
  );
}

function validProfile(p: Profile) {
  return (
    !!p &&
    typeof p.name === 'string' &&
    typeof p.task === 'string' &&
    typeof p.rest === 'string' &&
    typeof p.hand === 'string' &&
    typeof p.hasHome === 'boolean' &&
    Number.isInteger(p.x) &&
    Number.isInteger(p.y) &&
    [p.wood, p.stone, p.color].every((n) => Number.isSafeInteger(n) && n >= 0) &&
    [p.health, p.food, p.fatigue, p.stamina, p.max].every((n) => Number.isFinite(n) && n >= 0 && n <= 100)
  );
}

function isPoint(p: Point): boolean {
  return !!p && Number.isFinite(p.x) && Number.isFinite(p.y);
}

/** Full replacement. Dropping malformed entries individually could despawn live NPCs. */
export function readNpcSnapshot(payload: unknown): { tick: number; npcs: Npc[] } | null {
  const packet = payload as { tick: number; npcs: Npc[] } | null;
  if (!packet || !Number.isSafeInteger(packet.tick) || packet.tick < 0 || !Array.isArray(packet.npcs))
    return null;
  const ids = new Set<string>();
  for (const npc of packet.npcs) {
    if (
      !isPoint(npc) ||
      typeof npc.id !== 'string' ||
      !npc.id ||
      ids.has(npc.id) ||
      !directions.includes(npc.facing) ||
      !validState(npc) ||
      (npc.target !== undefined && !isPoint(npc.target))
    )
      return null;
    ids.add(npc.id);
  }
  return packet;
}
