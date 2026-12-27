const weather = {
  clear: ['Ясно', 0, 0, 0],
  clouds: ['Облачно', .07, 0, 0],
  overcast: ['Пасмурно', .22, 0, 0],
  rain: ['Дождь', .28, .55, 0],
  storm: ['Гроза', .4, 1, 0],
  fog: ['Туман', .12, 0, 1],
} as const;
type Kind = keyof typeof weather;
export type Sky = { kind: Kind; previous: Kind; since: number };

export function readSky(payload: unknown, tick: number): Sky | undefined {
  const sky = (payload as {sky?: Sky} | null)?.sky;
  if (sky && typeof sky.kind === 'string' && Object.hasOwn(weather, sky.kind) &&
      typeof sky.previous === 'string' && Object.hasOwn(weather, sky.previous) &&
      Number.isSafeInteger(sky.since) && sky.since >= 0 && sky.since <= tick) return sky;
}

const clamp = (v: number) => Math.min(1, Math.max(0, v));
function smooth(t: number) {
  const v = clamp(t);
  return v * v * (3 - 2 * v);
}

export function lighting(tick: number, sky: Sky) {
  const minutes = 480 + tick / 1000;
  const day = Math.floor(minutes / 1440);
  const hour = (minutes % 1440) / 60;
  const sun = smooth((hour - 5) / 2) * smooth((21 - hour) / 3);
  const gold = Math.max(0, 1 - Math.min(Math.abs(hour - 6.3) / 2, Math.abs(hour - 18.5) / 1.8));
  const phase = (minutes - 720) / (1440 * 8) * Math.PI * 2;
  const moon = .5 + .5 * Math.cos(phase);
  const elapsed = tick - sky.since;
  const progress = smooth(elapsed / 40000);
  const before = weather[sky.previous], after = weather[sky.kind];
  const mix = (i: 1|2|3) => before[i] + progress * (after[i] - before[i]);
  const rain = mix(2);
  const storm = sky.kind === 'storm' ? progress : sky.previous === 'storm' ? 1-progress : 0;
  const flash = storm * Math.max(0, 1 - tick % 17000 / 380);
  const time = [Math.floor(hour), Math.floor(minutes % 60)].map(n => String(n).padStart(2,'0')).join(':');
  return {
    day: day+1, time, label: after[0], sun, gold, rain, fog: mix(3), cloud: mix(1), flash,
    wet: Math.max(rain, before[2] * (1-smooth(elapsed/95000))),
    darkness: (1-sun) * (.91 - .11 * moon), moon,
  };
}

// Tile-centre supercover. Illuminate the obstacle itself but stop behind it.
// At exact corners two touching blockers seal the gap.
export function reaches(x: number, y: number, dx: number, dy: number,
  blocked: (x:number,y:number)=>boolean) {
  const a = Math.abs(dx), b = Math.abs(dy), sx = Math.sign(dx), sy = Math.sign(dy);
  for (let i=0,j=0; i<a || j<b;) {
    const u=(2*i+1)*b, v=(2*j+1)*a;
    if (u===v && blocked(x+sx,y) && blocked(x,y+sy)) return false;
    if (u<=v) { x+=sx; i++; }
    if (v<=u) { y+=sy; j++; }
    if ((i<a || j<b) && blocked(x,y)) return false;
  }
  return true;
}
