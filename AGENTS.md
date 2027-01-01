# AGENTS.md

Перед любой задачей открой и выполни [общие инструкции](../shared/AGENTS.md). Обязательный навык — `valley-context`, для интерфейса и ввода также `valley-ui`. Если Codex не показал навык, открой соответствующий `../shared/skills/<имя>/SKILL.md` напрямую. При отсутствии shared проверь его рядом с основной рабочей копией проекта. Если он недоступен, сообщи об этом до изменения кода.

Карта репозитория для агентов. Открывай строку из таблицы и работай в ней. Не обходи дерево проекта и не запускай субагента на разведку, если вопрос уже есть ниже.

Подробный фронтенд (генерация, берег, игрок, инвентарь, сбор) — `frontend/AGENTS.md`. Роуты, схема БД и транзакции — `backend/README.md`. Запуск — корневой `README.md`.

## Работа через PR

Для реализации изменений в foxxman/valley используй [valley-pr](.agents/skills/valley-pr/SKILL.md). По умолчанию создай отдельную ветку от актуальной main, проверь изменения локально, сделай коммит, отправь ветку и открой PR. Вливай через GitHub после успешных backend и frontend на последнем коммите. Проверь CI после слияния. При параллельной работе изолируй свою рабочую копию.

Каждую реализацию сопровождай автотестами. Покрой обычные сценарии, все выявленные крайние случаи, возможные ошибки, регрессии и узкие места. До создания PR запусти проверки затронутых частей и добейся их успешного завершения.

После каждого влитого PR обнови локальные сервисы игры до актуальной `origin/main` по инструкции в `valley-pr`. Перезапусти только работающие сервисы приложения. Сохрани чужие рабочие копии, процессы и данные. Проверь доступность и сообщи результат или причину пропуска.

Для вопросов и ревью сохраняй режим чтения. Если пользователь ограничил задачу локальными правками или попросил остановиться на PR, соблюдай эту границу.

При изменении доступных игроку механик, предметов и управления обновляй [Полевой журнал](frontend/GUIDE.md) и его тесты в той же задаче.

## Что это

Монорепозиторий: `frontend/` (Vite, React для входа и HUD, Phaser для мира) и `backend/` (Go, `net/http`, PostgreSQL). Миграции применяются при старте сервера.

Игра задаётся парой `worldSeed` и `generatorVersion`. Клиент рисует мир, Go воспроизводит исходную клетку при добыче и проверяет журнал `map_cells` под блокировкой. Живые позиции хранятся в памяти, точки возврата — в `player_positions` по паре игрок + игра.

Сутки, погода, свет, факелы и реакция NPC описаны в [WEATHER.md](WEATHER.md). Там собраны параметры, сетевой контракт, карта исходников и сценарии проверки.

## Куда смотреть

| Вопрос | Куда идти |
| --- | --- |
| Экраны, окна, кнопки, HUD и управление в меню | Для создания, изменения и ревью интерфейса используй [valley-ui](.agents/skills/valley-ui/SKILL.md) |
| Совместимость карт и серверный генератор | `backend/WORLD.md`, `backend/internal/worldgen/`, `frontend/src/game/world/version.ts`. Эталоны v1 общие для Go и TS |
| Возврат игрока | `backend/POSITION.md`, `frontend/src/game/map/position.ts` |
| Область журнала 11×11 чанков | `backend/internal/mapstate/window.go`, `frontend/src/game/map/window.ts` |
| Пиксельные текстуры, камера, глубина и ходьба | `frontend/VISUAL.md`, `frontend/src/game/visual/` |
| Пруд, камни, деревья, цветы, спавн | `frontend/src/game/world/generate-chunk/` (`pond.ts`, `stoneRidge.ts`, `decor.ts`, `spawn.ts`). Алгоритм уже расписан в `frontend/AGENTS.md` |
| Угол берега, стык воды и суши | `frontend/src/game/world/terrainVisual.ts`. Берег в журнал не пишется |
| Тип тайла и проходимость | `frontend/src/game/world/tiles.ts` |
| Чанк, сид, журнал поверх генерации | `frontend/src/game/world/chunkWorld.ts` |
| Клавиши, полоска прочности, запекание чанка | `frontend/src/game/scenes/WorldScene.ts`. Это склейка сцены, не правила движения и не правила удара |
| Ходьба, взгляд, коллизии | `frontend/src/game/entities/Player.ts` |
| Чужой спрайт, в том числе в воде | `frontend/src/game/entities/RemoteAvatar.ts`, `frontend/src/game/entities/swim.ts` |
| Земледелие, сушка, ток и личное хозяйство жителей | [FARMING.md](FARMING.md), [алгоритм ИИ](backend/SIMULATION.md#личное-земледелие), `backend/internal/gather/yard.go`, `frontend/src/game/world/yard.ts` |
| Разговоры, занятость, подарки, бартер и история сделок | [TRADE.md](TRADE.md), backend/internal/simulation/{conversation,barter}.go, backend/internal/inventory/barter.go, frontend/src/game/trade/ |
| Симуляция, зайцы и странники | `backend/SIMULATION.md`, `backend/internal/simulation/`, `frontend/src/game/npc/` |
| Сутки, погода, луна, часы под мини-картой | [WEATHER.md](WEATHER.md#часы-и-синхронизация), `backend/internal/simulation/climate.go`, `frontend/src/game/visual/sky.ts`, `frontend/src/game/visual/Atmosphere.ts` |
| Укрытия, туман, гроза и двери странников | [Поведение NPC](WEATHER.md#поведение-npc), `backend/internal/simulation/{wanderer,rabbit,doors,terrain}.go`, `backend/cmd/server/main.go` |
| Факел в руке, в воде и на опоре | [Факелы](WEATHER.md#факелы), `backend/internal/inventory/equipment.go`, `backend/internal/mapstate/place.go`, `frontend/src/game/visual/avatar.ts` |
| Мягкие тени, суммирование света | [Тени и перекрытие света](WEATHER.md#тени-и-перекрытие-света), `frontend/src/game/visual/torchLight.ts`, `frontend/tests/torchLight.test.ts` |
| Постройки, крыши, завалы и мосты | `frontend/src/game/placement/`, `frontend/src/game/roof/`, `frontend/src/game/world/bridge.ts`, `backend/internal/mapstate/` |
| Мини-карта | `frontend/src/game/ui/Minimap.ts` |
| Ключи текстур мира | `frontend/src/game/assets.ts` |
| Иконка предмета в рюкзаке | `frontend/src/game/inventory/icons.ts` |
| Общие сундуки | `frontend/src/game/storage/`, `backend/internal/{httpapi,gather,inventory}/storage.go`, миграция 011 |
| Установка сундука | `frontend/src/game/placement/`, `backend/internal/gather/place.go`, `backend/internal/mapstate/place.go`, `backend/internal/inventory/consume.go` |
| Модалка инвентаря | `frontend/src/game/inventory/` |
| Крафт и рецепты | `frontend/src/game/craft/`, `backend/internal/craft/`. Тултип — `frontend/src/game/ui/Tooltip.tsx` |
| HTTP журнала, сбора и удара на клиенте | `frontend/src/game/map/api.ts` |
| Какая клетка под клавишей E | Сначала `WorldScene.currentTarget` проверяет факел, затем `frontend/src/game/world/gatherTarget.ts` выбирает другие цели |
| WebSocket, чужие координаты, конверт `map` | `frontend/src/game/net/channel.ts`, `backend/internal/realtime/`, `backend/internal/presence/` |
| Сборка процесса | `backend/cmd/server/main.go` |
| Роуты | `backend/internal/httpapi/` — `auth.go`, `games.go`, `inventory.go`, `map.go`, `craft.go`, `realtime.go`, `swagger.go` |
| Сбор цветка и удар | `backend/internal/gather/nodes.go`, `backend/internal/gather/service.go` |
| Рецепты | `backend/internal/craft/recipes.go`. Хватит ли места после списания — `backend/internal/inventory/exchange.go` |
| Журнал клеток | `backend/internal/mapstate/` |
| Рюкзак и выдача предмета | `backend/internal/inventory/` |
| Миграции `001`…`027` (019 часы, 020 мосты, 021 факелы) | `backend/internal/db/migrations/` |
| Конфиг сервера | `backend/internal/config/config.go`, корневой `.env.example` |
| Swagger | `GET /swagger/index.html`, спека в `backend/docs/` |
| CI на PR и push в `main` | `.github/workflows/ci.yml`: `go vet`, `go test -race` с Postgres, `npm run build`, `npm test` |

Новая картинка: файл в `frontend/public/assets/{soil,water,stones,vegetation,items}/`, ключ в `assets.ts`, описание в `frontend/public/assets/README.md`. Иконка, которой нет на карте, ещё и в `inventory/icons.ts`. Исходные паки Kenney лежат вне репозитория, в `/Users/maxim/work/game_images/`.

## Числа, которые не нужно заново искать

Источник правды по удару — `backend/internal/gather/nodes.go`. Клиентская полоска читает полную прочность из `frontend/src/game/world/nodes.ts`. Если числа разойдутся, верен сервер.

- Сутки занимают 24 активные минуты, старт в 08:00. Часы останавливаются после выхода последнего игрока. Погода общая для мира. Она меняет картинку и поведение NPC, характеристики игрока сохраняются.
- Один факел за 1 `wood`, стопка до 20. Горит постоянно. E в инвентаре занимает руку, Enter начинает установку из стопки. В мире E снимает факел. Слой `torch` независим от опоры.
- Урон голой руки или руки с факелом — 1. Для подходящих целей деревянный топор или кирка добавляют 1, каменные добавляют 3. См. `backend/internal/equipment/definitions.go`. Числа ударов ниже приведены для голой руки.
- Дерево: 10 ударов, дроп 4 `wood`, слой `tree` очищается.
- Сплошной камень: 20 ударов, дроп 5 `stone`, `terrain` становится `grass`. Осколки не добываются.
- Цветы `flower-0`…`flower-3` собираются одним запросом, без прочности. Трава и кувшинки не собираются.
- Верстак (`workbench`, миграция 012) стоит 4 wood, занимает один слот, ставится как сундук. E открывает крафт на соседнем верстаке. Рецепты без RequiredStation доступны и через F, и на верстаке. Для будущих специальных рецептов задайте RequiredStation = craft.Workbench. Фильтр в frontend/src/game/craft/availability.ts, серверная проверка в craft/service.go и gather/place.go.
- Сундук: рецепт `chest`, 4 `wood`, в рюкзак кладётся 1 `chest` с `max_stack` 1. Размещение из рюкзака в квадрате 5×5, после установки блокирует движение. E открывает соседний общий сундук на 20 ячеек. Для прямого переноса между двумя сундуками оба должны соседствовать с игроком по сторонам клетки.
- Крафт проверяет место после списания ингредиентов. Источник правды — `planExchange`. Клиент повторяет ту же проверку в `frontend/src/game/craft/fit.ts`.
- Дистанция сбора и удара: клетка игрока или ортогональный сосед. Тайл 32 px.
- Рюкзак: 20 ячеек, 5 в ряд, свой у пары игрок + игра.
- Чанк 16×16. Сначала клиент запрашивает `GET /api/games/{id}/position`, затем `GET /api/games/{id}/map?cx=…&cy=…`. Рюкзак и рецепты загружаются независимо.

## Чего в игре нет

Пока отсутствуют выбрасывание предметов, снос прудов, чат, друзья, бой и поселения NPC. Сезоны, ветер, звук и влияние погоды на характеристики игрока [отложены](WEATHER.md#что-отложено).
