# Curated game textures

Organized under `public/assets/`:

| Folder | Contents |
|--------|----------|
| `soil/` | base ground (`grass.png`) |
| `water/` | water and shore |
| `stones/` | stone and shards |
| `vegetation/` | trees, flowers, tufts, lilies |
| `items/` | inventory icons that are not placed on the map |
| `player.png` | player (assets root) |

| File | Role | Base orientation (angle 0) |
|------|------|------------------------------|
| `soil/grass.png` | Interior plains | — |
| `water/shore_channel.png` | Vertical channel | 16×16 |
| `water/shore_end.png` | Dead end open south | 16×16 |
| `water/shore_pool.png` | Isolated pool | 16×16 |
| `water/water_ripple.png` | Open water ripple | 16×16 |
| `water/water.png` | Pond interior | — |
| `water/shore_straight.png` | Straight shore | grass on TOP |
| `water/shore_corner.png` | Outer corner (land wraps water) | grass TOP-LEFT |
| `water/shore_corner_inner.png` | Inner corner (land tip on water) | corner TOP-LEFT |
| `stones/stone.png` | Solid stone (blocked) | — |
| `stones/stone_shards.png` | Stone shards on grass (walkable) | — |
| `vegetation/tree_small.png` | Small tree overlay (on grass) | — |
| `vegetation/flower_0.png` … `flower_3.png` | Flower overlays (walkable) | — |
| `vegetation/lily.png` | Lilies on water (overlay) | — |
| `vegetation/grass_tuft_1.png` | Grass tuft on land (overlay) | — |
| `items/wood.png` | Wood item icon (bag only) | — |
| `items/stone.png` | Stone item icon (bag only), Kenney Tiny Farm | — |
| `items/chest.png` | Chest in inventory and world, Kenney Roguelike RPG | — |
| `items/workbench.png` | Original 16×16 pixel art, workbench with hammer and vise, inventory and world | — |
| `player.png` | Player | — |

Source: Kenney Roguelike RPG / Characters (CC0).

Autotile: `src/game/world/terrainVisual.ts`.
Generation: `generate-chunk/`.

## Wooden buildings (32 px grid)

- `buildings/wall/00…15.png` — N=1, E=2, S=4, W=8. 00v is the vertical isolated wall.
- `buildings/door/{h,v}_{closed,open}.png` — same 32×64 canvas as walls, offset −22 px from tile top.
- `buildings/floor/{h,v}0…3.png` — 32×32, four variants per orientation.
- `buildings/roof/` — 47 roof variants selected by adjacent edges and corners.
- `buildings/roof-tile.png` — inventory and recipe icon.
- `buildings/wood-post.png` — interior support and item icon.
- `buildings/rubble.png` — walkable pile of recoverable roof tiles.

### Деревянный мост

В `buildings/bridge/` находятся спрайты 32×32. Кадры 00–15 кодируют открытые стороны битами север 1, восток 2, юг 4, запад 8. Кадры 16–31 повторяют маски с усиленными углами над столбом. Кадр 32 показывает опору до установки настила. Для предмета используется 10. Основа досок сгенерирована для игры, бортики и угловые крепления собраны по сетке.

Оригинальные пиксельные предметы отдыха и интерьера (32×32, items/): straw-mat.png, sleeping-bag.png, campfire.png, chair.png, bed.png, soft-bed.png, royal-bed.png, window.png, stove.png, table.png, wardrobe.png, rug.png, nightstand.png, planter.png, painting.png.

`vegetation/berries.png` — оригинальный пиксельный куст диких ягод 32×32, ключ berries. `vegetation/berry_bush.png` — тот же куст без плодов после сбора, ключ berry-bush.

Пшеница. Оригинальные пиксельные текстуры почвы soil/tilled, стадий vegetation/wheat-{sown,sprout,heading,ripe}, стерни vegetation/stubble, диких колосьев vegetation/wild-wheat и остатка vegetation/wheat-cut. Колосья 32×40 закреплены за нижний край. Зерно и сноп — items/wheat-grain и items/wheat-sheaf. Инструменты для руки и рюкзака рисует visual/heldItems.ts.

## Сушка и обмолот

В items лежат dry-sheaf.png, straw.png, straw-bale.png, drying-rack.png и threshing-floor.png. Два последних изображения служат также пустыми состояниями построек. Тюк и суслон занимают клетку, стойка две по горизонтали, ток квадрат 2×2. Точка отрисовки — верхний левый угол. Цеп задаётся пиксельным рисунком в [heldItems.ts](../../src/game/visual/heldItems.ts).

Суслон и стойка используют имена stook и drying-rack с суффиксами -fresh1…3 и -dry1…3 по трём уровням заполненности. Для тока используются floor-loaded.png, floor-working.png и floor-ready.png. Список сменных кадров и выбор по состоянию партии в [yard.ts](../../src/game/world/yard.ts), загрузка в [WorldScene.ts](../../src/game/scenes/WorldScene.ts). При добавлении состояний обновляйте [проверки файлов](../../tests/yard.test.ts).
