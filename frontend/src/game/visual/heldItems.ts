// Native pixels shared by the inventory icon and the avatar's hand.
const axe = [
  '   oo    ', '  oHHHoo ', '  oMMHHHo', '  oDDMMHo', '   oboDHo', '   obo oo',
];
const pick = [
  '    oo    ', '  ooHHoo  ', ' oHMMMMHo ', 'oMDooboDMo', 'oo  obo oo', '    obo   ',
];

function tool(name: string, head: string[], gripX: number, stone: boolean) {
  const shaft = ' '.repeat(gripX - 1) + 'obo';
  const rows = [...head, shaft, shaft, shaft, shaft, shaft, shaft, shaft.replace('b', 'o')];
  const palette: Record<string, string> = {
    F: '#ff5620', Y: '#ffb51b', W: '#fff6a4', o: '#382933', b: '#c5864b', H: stone ? '#ecf8ff' : '#ffe399',
    M: stone ? '#a6bbcc' : '#da9a50', D: stone ? '#647489' : '#91502f',
  };
  const rects = rows.flatMap((row, y) => [...row].map((p, x) => p === ' ' ? '' :
    `<rect x="${x}" y="${y}" width="1" height="1" fill="${palette[p]}"/>`)).join('');
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-3 -1 16 16" shape-rendering="crispEdges">${rects}</svg>`;
  return { name, rows, palette, gripX, gripY: 10, icon: 'data:image/svg+xml,' + encodeURIComponent(svg) };
}

const hoe = ['  oooooo ', '  oHHHMMo', '  obooDDo', '  obo oDo', '  obo  oo', '  obo    '];
const tools = new Map([
  ['flail', tool('Молотильный цеп', [
    '  oooo   ', '  oHoMooo', '  obo oHo', '  obo oMo', '  obo oDo', '  obo ooo',
  ], 3, false)],
  ['wood-hoe', tool('Деревянная мотыга', hoe, 3, false)],
  ['stone-hoe', tool('Каменная мотыга', hoe, 3, true)],
  ['stone-sickle', tool('Каменный серп', [
    '   ooooo ', '  oHHMMMo', ' oMo  oDo', ' oo   oDo', '    ooMo ', '   oMDo  ',
  ], 4, true)],
  ['stone-shovel', tool('Каменная лопата', [
    '    o    ', '   oHo   ', '  oHHMo  ', ' oHHMMDo ', ' oHMMMDo ', '  ooDoo  ',
  ], 4, true)],
  ['torch', tool('Факел', [
    '     F   ', '   FFY   ', '  FYYFF  ', '  FYWYF  ', '   YWY   ', '  oDDDo  ',
  ], 4, false)],
  ['wood-axe', tool('Деревянный топор', axe, 4, false)],
  ['stone-axe', tool('Каменный топор', axe, 4, true)],
  ['wood-pickaxe', tool('Деревянная кирка', pick, 5, false)],
  ['stone-pickaxe', tool('Каменная кирка', pick, 5, true)],
]);

export const heldItem = (slug?: string) => tools.get(slug ?? '');
