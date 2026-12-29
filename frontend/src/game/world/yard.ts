export type Batch = {
  kind: 'stook' | 'drying-rack' | 'threshing-floor' | 'straw-bale';
  x: number; y: number; count: number; hits: number; done: number; due: number;
};

export function footprintSize(slug: string) {
  if (slug === 'drying-rack') return {width:2, height:1};
  if (slug === 'threshing-floor') return {width:2, height:2};
  if (slug === 'wheat-sheaf' || slug === 'straw-bale') return {width:1, height:1};
}

export function readBatch(raw?: string | null): Batch | null {
  if (!raw) return null;
  try {
    const b = JSON.parse(raw);
    if (!['stook','drying-rack','threshing-floor','straw-bale'].includes(b.kind) ||
      ![b.x,b.y,b.due,b.count,b.hits,b.done].every(Number.isSafeInteger) ||
      b.count < 0 || b.count > 20 || b.hits < 0 || b.hits > 2 || b.done < 0 || b.done > 10) return null;
    return b;
  } catch { return null; }
}

export function yardAction(b: Batch, tick: number, hand: string) {
  if (b.kind === 'straw-bale') return 'yard-idle';
  if (b.due) return tick >= b.due ? 'yard-take' : 'yard-wait';
  if (b.count && hand === 'flail') return 'yard-hit';
  if (b.done) return 'yard-take';
  return b.count ? 'yard-idle' : 'yard-load';
}

export function yardStatus(b: Batch, tick: number) {
  if (b.due) {
    const left = Math.ceil((b.due-tick)/1000);
    return left <= 0 ? 'Сухие снопы × '+b.count :
      'Сушка × '+b.count+' · '+Math.floor(left/60)+':'+String(left%60).padStart(2,'0');
  }
  if (b.kind === 'threshing-floor' && (b.count || b.done)) {
    return [b.count && 'Снопы × '+b.count+' · Удары '+b.hits+'/3',
      b.done && 'Зерно × '+5*b.done+' · Солома × '+2*b.done].filter(Boolean).join('\n');
  }
  return '';
}

export function yardFrame(b: Batch,tick: number) {
  if (b.kind === 'straw-bale') return b.kind;
  if (b.kind === 'threshing-floor') {
    if (b.count) return b.done || b.hits ? 'floor-working' : 'floor-loaded';
    return b.done ? 'floor-ready' : b.kind;
  }
  if (!b.count) return b.kind;
  const level = Math.ceil(b.count*3/(b.kind === 'stook' ? 6 : 20));
  return b.kind+'-'+(tick>=b.due?'dry':'fresh')+level;
}

export const yardFrames = ['floor-loaded','floor-working','floor-ready',
  ...['stook','drying-rack'].flatMap(kind => ['fresh','dry'].flatMap(s => [1,2,3].map(n => kind+'-'+s+n)))];
