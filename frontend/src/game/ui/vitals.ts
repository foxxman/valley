export type RestPose = { kind: string; x: number; y: number };

export type Vitals = {
  health: number;
  stamina: number;
  max: number;
  food: number;
  fatigue: number;
  bonus: number;
  remaining: number;
  seconds: number;
  rest: RestPose & { comfort: number };
  error?: string;
};

export function readVitals(input: unknown): Vitals | undefined {
  const v = input as Vitals;
  if (
    !v ||
    typeof v.rest?.kind !== 'string' ||
    !Number.isInteger(v.rest.x) ||
    !Number.isInteger(v.rest.y) ||
    ![v.health, v.stamina, v.max, v.food, v.fatigue, v.rest.comfort].every(
      (n) => Number.isFinite(n) && n >= 0 && n <= 100,
    ) ||
    ![v.remaining, v.bonus, v.seconds].every((n) => Number.isFinite(n) && n >= 0)
  )
    return;
  return v;
}

export function pace(v: Vitals | undefined, water: boolean, sprint: boolean) {
  if (v?.rest.kind) return 0;
  if (water) return v && v.stamina <= 0 ? 0.5 : 1;
  return sprint && v && v.stamina > 0 && v.fatigue < 100 ? 1.6 : 1;
}
