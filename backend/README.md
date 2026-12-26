# Backend

HTTP API игры на Go и PostgreSQL. Роутер — `net/http.ServeMux`. Миграции применяются при старте процесса.

## Архитектура

`cmd/server` собирает процесс: читает конфиг, открывает пул соединений, прогоняет миграции и регистрирует HTTP-хендлеры. Бизнес-правила живут в сервисах, SQL — в репозиториях. Хендлеры зависят от интерфейсов, не от конкретных репозиториев.

```mermaid
flowchart TD
  server["cmd/server"] --> httpapi["internal/httpapi"]
  server --> health["internal/health"]
  httpapi --> auth["internal/auth"]
  httpapi --> game["internal/game"]
  httpapi --> inventory["internal/inventory"]
  httpapi --> gather["internal/gather"]
  httpapi --> craft["internal/craft"]
  httpapi --> realtime["internal/realtime"]
  httpapi --> presence["internal/presence"]
  presence --> realtime
  presence --> game
  gather --> mapstate["internal/mapstate"]
  gather --> inventory
  craft --> inventory
  craft --> game
  gather --> presence
  gather --> game
  inventory --> game
  auth --> player["internal/player"]
  auth --> db[(PostgreSQL)]
  game --> db
  inventory --> db
  mapstate --> db
  player --> db
  health --> db
```

| Пакет | Роль |
| --- | --- |
| `cmd/server` | Точка входа и сборка зависимостей |
| `internal/config` | Переменные окружения |
| `internal/logger` | `slog` в stdout |
| `internal/db` | Пул pgx и встроенные SQL-миграции |
| `internal/httpapi` | Роуты, cookie, JSON-ошибки, Swagger UI |
| `internal/health` | `GET /healthcheck` |
| `internal/auth` | Регистрация, вход, JWT access, refresh-токены |
| `internal/player` | Игрок и таблица `players` |
| `internal/game` | Игры владельца и таблица `games` |
| `internal/inventory` | Каталог предметов и рюкзак пары игрок + игра |
| `internal/mapstate` | Журнал клеток `map_cells`: чтение игры, заявка слоя `flora` и удар по прочности внутри чужой транзакции |
| `internal/gather` | Сбор цветка и удар по дереву или камню: одна транзакция на клетку и рюкзак, проверка дистанции по presence |
| `internal/craft` | Рецепты и создание предмета: списание ингредиентов и выдача результата в одной транзакции |
| `internal/realtime` | Канал сообщений: соединения, комнаты, рассылка конвертов |
| `internal/presence` | Кто сейчас в игре и где стоит. Сохранение позиции в PostgreSQL, см. [POSITION.md](POSITION.md) |
| `docs` | Сгенерированная OpenAPI-спека |

Запрос идёт так: хендлер читает JSON и cookie, сервис проверяет правила, репозиторий пишет в Postgres. Ошибки сервиса хендлер переводит в код и JSON вида `{ "error": { "code", "message" } }`.

Сессия состоит из двух HttpOnly cookie. `access_token` — JWT с коротким сроком, путь `/`. `refresh_token` хранится в базе только как хеш, путь `/api/auth`. При обновлении сессии старый refresh удаляется и выпускается новая пара.

`GET /api/ws` — общий канал живых сообщений, комната игры `game:{id}`. Присутствие: клиент шлёт `subscribe` и `position`, сервер отвечает `snapshot`, `joined`, `moved`, `left`. После успешного сбора или удара в ту же комнату уходит конверт `map`: клетка журнала `{ "x", "y", "layers" }`. Рюкзак в этот конверт не входит. Игра, сид и вход в мир остаются обычными HTTP-запросами: достаточно знать id игры. Последние координаты записываются в player_positions каждые 5 секунд, при отключении и при штатной остановке.

При создании игры можно передать `worldSeed` — целое число от 0 до 4 294 967 295. Если поле пустое, сервер выбирает сид сам и сохраняет его в игре. Одинаковый сид в рамках одной версии генератора собирает одну и ту же карту. Уже существующие игры при миграции получают сид `42`, как раньше на клиенте.

Инвентарь принадлежит паре игрок + игра. `GET /api/games/{id}/inventory` возвращает рюкзак текущего игрока: `capacity` (сейчас 20) и `slots`. В списке только занятые ячейки, пустые строки в базе не хранятся. У ячейки есть `index` от 0 до 19, `quantity` и предмет (`id`, `slug`, `name`, `iconKey`, `description`, `maxStack`). Чужой рюкзак не отдаётся. Если игры нет, ответ `game_not_found`.

Журнал карты хранит только текущее состояние, не историю. Одна таблица `map_cells` на все игры, строки разделены `game_id`. Нет строки — этот слой по-прежнему берётся из сида мира. `value NULL` — слой явно очищен. Непустое `value` — замена. Слои: `terrain`, `tree`, `flora`, `feature`, `durability`. Сбор цветка пишет только `flora` (очистка). Удар пишет `durability` как остаток прочности. Пока строки нет, объект целый: у дерева прочность 10, у сплошного камня 20. Удар, который доводит остаток до нуля, пишет `durability = NULL` и снимает объект: у дерева `tree = NULL`, у камня `terrain = "grass"`. Берег в журнал не кладётся, он по-прежнему считается на клиенте. `GET /api/games/{id}/map?cx=-1&cy=2` отдаёт изменения в квадрате 11×11 чанков вокруг указанного чанка. Без параметров центр (0,0). Передавайте обе координаты вместе, для отрицательных координат округляйте вниз. Границы включают левый и верхний край и исключают правый и нижний. Ошибка этой загрузки не пускает в мир.

`POST /api/games/{id}/actions/gather` и `POST /api/games/{id}/actions/strike` принимают `{ "x", "y", "kind" }`. Игрок должен стоять в комнате `game:{id}` и быть на этой клетке или на ортогональном соседе (тайл 32 px). После коммита хендлер шлёт в комнату конверт `map` с записанной клеткой. Сбор (`kind` — один из `flower-0` … `flower-3`) возвращает рюкзак и клетку. Удар (`kind` — `tree` или `stone`) возвращает `{ "broken", "cell" }`. Пока объект стоит, `broken` равен `false` и рюкзака в ответе нет. На ударе до нуля `broken` равен `true`, в ответе тот же рюкзак, что у `GET` инвентаря. Дерево даёт 4 древесины (`wood`), сплошной камень — 5 камней (`stone`). Сила руки равна 1, поэтому целое дерево падает за 10 ударов, а камень за 20. Урон считает сервер, клиент его не присылает.

Сбор идёт одной транзакцией, и уникальный ключ `(game_id, x, y, layer)` — это мьютекс. Сначала `INSERT ... ON CONFLICT DO NOTHING`: вторая параллельная заявка той же клетки ждёт первую. Если вставка прошла, сервер проверяет вид цветка по генератору и откатывает несовпадение. Если строка уже была, она читается `SELECT value ... FOR UPDATE`. Цветок в `value` заменяется на `NULL`, и выдаётся этот slug, а не `kind` клиента. `NULL` или не цветок — `already_taken`, предмета нет.

Удар тоже одна транзакция. До чтения строк берётся advisory lock по `game_id` и ключу `cell:x,y`: у целого дерева строки ещё нет, и `FOR UPDATE` ничего бы не заблокировал. Два одновременных удара сериализуются и оба снимают прочность. Очищенный `tree` или очищенный `durability` — `already_taken`. Добыча выдаётся только удару, который записал нуль. Промежуточный удар рюкзак не открывает.

Перед чтением ячеек рюкзака берётся transaction-scoped advisory lock по `game_id` и `player_id`: `FOR UPDATE` по пустому рюкзаку ничего не блокирует, и два сбора разных цветов одним игроком могли бы оба занять слот 0. Рюкзак блокируется только после клетки, чтобы не поймать deadlock. `Grant` принимает количество и либо размещает его целиком (сначала существующие пачки до `max_stack`, потом пустые слоты), либо возвращает `bag_full` и не пишет ничего. Если места нет, транзакция откатывается целиком: цветок остаётся на карте, а у объекта сохраняется прежний остаток прочности.

`GET /api/games/{id}/recipes` отдаёт рецепты с именами и иконками из каталога `items`. Базовые рецепты `chest` и `workbench` стоят по 4 `wood` и дают один предмет с max_stack 1. `POST /api/games/{id}/actions/craft` принимает `{ "recipe": "chest" }`. В одной транзакции рюкзак блокируется тем же advisory lock, ингредиенты списываются с младших индексов ячеек, затем результат кладётся как `Grant`: сначала существующая пачка до `max_stack`, потом пустой слот. Слот, который обнулился при списании, считается пустым. Если после этого результат не помещается, транзакция откатывается и ответ `bag_full`. Если ингредиентов меньше, чем в рецепте, ответ `missing_ingredients`, рюкзак не меняется. У сундука `max_stack` равен 1, поэтому ему нужна свободная ячейка: пачка ровно из 4 древесины её освобождает, а пачка больше 4 в заполненном рюкзаке — нет. Сам крафт не меняет карту.

`POST /api/games/{id}/actions/place` принимает `{"x":10,"y":10,"slot":1,"kind":"chest"}`. Индекс с нуля. Допустимы клетки в двух шагах по каждой оси включая углы, кроме клеток живых игроков. Разрешены трава и осколки без деревьев, цветов и других объектов. Для верстака передайте `"kind":"workbench"`. Оба объекта блокируют движение. При размещении учитывается хитбокс каждого игрока шириной 0,6 тайла. Сервер воспроизводит клетку и читает журнал под той же блокировкой, что при ударе. В одной транзакции записывает вид объекта в `feature` и списывает единицу из выбранной ячейки. Занятый тайл даёт 409 placement_blocked, изменившийся слот — 409 missing_item. После commit автор получает рюкзак и клетку, комната получает только клетку в конверте map. Снятие пока недоступно. Тесты в `internal/gather/place_test.go` и `internal/httpapi/map_test.go`.

Сервер воспроизводит исходный чанк по `generatorVersion` и `worldSeed`, проверяет ресурс с учётом журнала под блокировкой. Подробности и тесты совместимости см. в [WORLD.md](WORLD.md). Дистанция измеряется от последней позиции, сообщённой клиентом.

Роуты:

| Метод | Путь | Доступ |
| --- | --- | --- |
| `GET` | `/healthcheck` | открытый |
| `POST` | `/api/auth/register`, `/api/auth/login` | открытые |
| `POST` | `/api/auth/refresh`, `/api/auth/logout` | `refresh_token` |
| `GET` | `/api/auth/me` | `access_token` |
| `POST`, `GET` | `/api/games` | `access_token` |
| `GET`, `PATCH` | `/api/games/{id}` | `access_token` |
| `GET` | `/api/games/{id}/inventory` | `access_token`, только свой рюкзак |
| `GET` | `/api/games/{id}/map` | `access_token`, журнал окна 11×11 чанков |
| `POST` | `/api/games/{id}/actions/gather` | `access_token`, сорвать цветок в свой рюкзак |
| `POST` | `/api/games/{id}/actions/strike` | `access_token`, один удар рукой по дереву или камню |
| `GET` | `/api/games/{id}/recipes` | `access_token`, список рецептов |
| `GET` | `/api/games/{id}/chests/{x}/{y}` | `access_token`, содержимое соседнего сундука |
| `POST` | `/api/games/{id}/actions/transfer` | `access_token`, перенос между хранилищами |
| `POST` | `/api/games/{id}/actions/place` | `access_token`, разместить сундук или верстак |
| `POST` | `/api/games/{id}/actions/craft` | `access_token`, создать предмет в свой рюкзак |
| `GET` | `/api/games/{id}/position` | `access_token`, координаты игрока в пикселях или null |
| `GET` | `/api/ws` | `access_token`, переход на WebSocket |
| `GET` | `/swagger/index.html` | открытый |

## Схема БД

Файлы лежат в `internal/db/migrations`. Имя файла — `001_name.sql`. При старте ещё не применённые версии выполняются по порядку, номер пишется в `schema_migrations`.

`players` — учётная запись.

| Колонка | Тип | Ограничения |
| --- | --- | --- |
| `id` | `UUID` | PK, `gen_random_uuid()` |
| `login` | `TEXT` | `^[a-zA-Z0-9_]{3,24}$`, уникален без учёта регистра |
| `password_hash` | `TEXT` | bcrypt |
| `created_at` | `TIMESTAMPTZ` | `now()` |

`refresh_tokens` — хеши refresh-токенов. Удаляются вместе с игроком.

| Колонка | Тип | Ограничения |
| --- | --- | --- |
| `id` | `UUID` | PK, `gen_random_uuid()` |
| `player_id` | `UUID` | FK → `players.id` `ON DELETE CASCADE` |
| `token_hash` | `TEXT` | уникальный |
| `expires_at` | `TIMESTAMPTZ` | |
| `created_at` | `TIMESTAMPTZ` | `now()` |

`games` — игры игрока. Удаляются вместе с владельцем.

| Колонка | Тип | Ограничения |
| --- | --- | --- |
| `id` | `UUID` | PK, `gen_random_uuid()` |
| `name` | `TEXT` | длина 1–40 |
| `owner_id` | `UUID` | FK → `players.id` `ON DELETE CASCADE` |
| `world_seed` | `BIGINT` | от 0 до 4 294 967 295 |
| `created_at` | `TIMESTAMPTZ` | `now()` |
| `updated_at` | `TIMESTAMPTZ` | `now()` |

`items` — каталог определений предметов. Миграция `005_map.sql` добавляет четыре цветка, `006_durability.sql` — древесину, `007_stone.sql` — камень, `008_chest.sql` — сундук, `012_workbench.sql` — верстак.

| slug | name | icon_key | max_stack |
| --- | --- | --- | --- |
| `flower-0` | Цветок I | `flower-0` | 99 |
| `flower-1` | Цветок II | `flower-1` | 99 |
| `flower-2` | Цветок III | `flower-2` | 99 |
| `flower-3` | Цветок IV | `flower-3` | 99 |
| `wood` | Древесина | `wood` | 99 |
| `stone` | Камень | `stone` | 99 |
| `chest` | Сундук | `chest` | 1 |
| `workbench` | Верстак | `workbench` | 1 |

Повторная вставка безопасна: `ON CONFLICT (slug) DO NOTHING`. Раннер и так применяет файл один раз.

Колонки каталога:

| Колонка | Тип | Ограничения |
| --- | --- | --- |
| `id` | `UUID` | PK, `gen_random_uuid()` |
| `slug` | `TEXT` | уникальный стабильный код |
| `name` | `TEXT` | подпись в инвентаре |
| `icon_key` | `TEXT` | ключ картинки на клиенте |
| `description` | `TEXT` | текст тултипа, по умолчанию пустая строка |
| `max_stack` | `INT` | от 1 до 999, по умолчанию 1 |
| `created_at` | `TIMESTAMPTZ` | `now()` |

`inventory_slots` — занятые ячейки рюкзака. Удаляются вместе с игрой и игроком. Пока предмет лежит в ячейке, строку каталога удалить нельзя.

| Колонка | Тип | Ограничения |
| --- | --- | --- |
| `game_id` | `UUID` | FK → `games.id` `ON DELETE CASCADE`, часть PK |
| `player_id` | `UUID` | FK → `players.id` `ON DELETE CASCADE`, часть PK |
| `slot_index` | `SMALLINT` | 0–19, часть PK |
| `item_id` | `UUID` | FK → `items.id` |
| `quantity` | `INT` | не меньше 1 |

Первичный ключ `(game_id, player_id, slot_index)` и есть индекс выборки рюкзака. Отдельного индекса на эти колонки нет.

`map_cells` — текущие замены слоёв карты. История не хранится. Удаляется вместе с игрой. `WHERE game_id = $1` читает только эту игру: `game_id` — первый столбец первичного ключа.

| Колонка | Тип | Ограничения |
| --- | --- | --- |
| `game_id` | `UUID` | FK → `games.id` `ON DELETE CASCADE`, часть PK |
| `x` | `INT` | часть PK |
| `y` | `INT` | часть PK |
| `layer` | `TEXT` | `terrain`, `tree`, `flora`, `feature`, `durability`, часть PK |
| `value` | `TEXT` | `NULL` значит слой очищен; нет строки — слой всё ещё от сида |

`schema_migrations` создаётся кодом, не SQL-файлом: `version TEXT` PK и `applied_at TIMESTAMPTZ`.

## Запуск

Обычный способ — из корня репозитория. Нужны Docker и Docker Compose. Если `.env` нет, `dev-up.sh` копирует его из `.env.example`.

```bash
bash scripts/dev-up.sh
```

В dev-режиме контейнер backend монтирует `backend/` и перезапускает процесс через Air после сохранения файлов. Postgres слушает `5432`, API — `8080`.

| Команда | Что делает |
| --- | --- |
| `bash scripts/dev-up.sh` | Собрать контейнеры и показать логи backend |
| `bash scripts/dev-restart.sh` | Перезапустить уже поднятые контейнеры |
| `bash scripts/dev-down.sh` | Остановить контейнеры, данные Postgres оставить |
| `bash scripts/dev-drop.sh` | Остановить контейнеры и удалить volumes |

Без Docker, когда Postgres уже доступен:

```bash
cd backend
export DATABASE_URL=postgres://game:game@localhost:5432/game?sslmode=disable
export JWT_SECRET=dev-only-secret-change-me-32bytes
go run ./cmd/server
```

Тесты:

```bash
cd backend
go test ./...
```

Переменные окружения:

| Переменная | По умолчанию | Смысл |
| --- | --- | --- |
| `DATABASE_URL` | обязательна | Строка подключения Postgres |
| `JWT_SECRET` | обязательна, минимум 32 символа | Секрет подписи access JWT |
| `HTTP_ADDR` | `:8080` | Адрес HTTP-сервера |
| `ACCESS_TTL` | `15m` | Срок `access_token` |
| `REFRESH_TTL` | `720h` | Срок `refresh_token` |
| `COOKIE_SECURE` | `false` | Флаг `Secure` у cookie |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | text | `json` переключает JSON-логи |

В Docker `DATABASE_URL` собирается из `POSTGRES_USER`, `POSTGRES_PASSWORD` и `POSTGRES_DB`.

## Swagger

Спека собирается из комментариев над хендлерами, а не из списка `HandleFunc`. После правки комментария, `json`-тегов или модели:

```bash
cd backend
go generate ./cmd/server
```

Команда обновляет `docs/docs.go`, `docs/swagger.json` и `docs/swagger.yaml`. Эти файлы компилируются в сервер, поэтому после генерации процесс нужно перезапустить. В dev-контейнере Air сделает это сам, если `docs/` смонтирован вместе с остальным кодом.

Страница: `http://localhost:8080/swagger/index.html`. **Try it out** ходит в этот же API. Сначала вызовите `login` или `register`: cookie HttpOnly, браузер приложит их к следующим запросам со страницы.

## Доступность рецептов

GET recipes возвращает весь каталог. По умолчанию у рецепта нет поля `requiredStation`, поэтому его видно в обоих меню. Для рецепта только на верстаке в `internal/craft/recipes.go` укажите `RequiredStation: Workbench`. Специальных рецептов в текущем каталоге пока нет.

При крафте на верстаке клиент отправляет, например, `{"recipe":"chest","station":{"x":9,"y":8}}`. Без верстака поле station отсутствует. До списания материалов сервер проверяет требования рецепта, живую позицию, соседство по стороне и наличие `feature=workbench` под блокировкой в той же транзакции. При недоступности станции возвращает HTTP 409 `station_required`. Тесты в `internal/craft/recipes_test.go` и `internal/gather/workbench_test.go`.

## Общие сундуки

Миграция 011 хранит занятые ячейки в `chest_slots` по игре, координатам и индексу 0…19. Существующие объекты `feature=chest` сразу доступны пустыми. Содержимое общее для всех игроков в игре. Для чтения и переноса сервер сверяет живую позицию с каждым затронутым сундуком. Допускается ровно одна клетка по горизонтали или вертикали.

Пример тела запроса переноса из рюкзака в сундук

```json
{"from":"bag","to":"9,8","slot":0,"itemId":"UUID предмета","quantity":1,"expected":6}
```

Оба адреса допускают координаты `x,y`. Адреса должны различаться. `bag` всегда принадлежит автору запроса. `expected` — исходный размер стопки. Сервер проверяет его и ID предмета под блокировкой. Ошибки `slot_changed` и `storage_full` дают HTTP 409 без списания. В транзакции сначала блокируются строки feature в порядке координат, затем при необходимости рюкзак тем же advisory lock, что и в крафте. Раскладку считает planExchange.

Ответ содержит поле bag только при участии рюкзака. После фиксации изменений комната получает WebSocket-событие `chest` с координатами каждого изменённого сундука. Клиенты перечитывают открытые хранилища. Проверки гонки и отката в `internal/gather/storage_test.go` требуют DATABASE_URL тестовой PostgreSQL.
