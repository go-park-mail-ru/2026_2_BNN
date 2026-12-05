# Handoff — требования модуля 4 (часть Сейрана)

## Как работаем

- Код в проект вставляет **Сейран сам**. Ассистент пишет шаги в чате: что, зачем, код. В проекте ничего не меняет без прямой просьбы.
- Каждый шаг сначала проверяется на копии проекта в scratchpad (сборка, `go vet`, тесты), и только потом выдаётся.
- Защита для команд в scratchpad: `cd "$S/..." || exit 1; [ "$(pwd)" = "$S/..." ] || exit 1`.
- Правила ментора: никаких констант в `models`, никаких дублей помощников между пакетами, логика не в `main`, `samber/lo`, моки через gomock, помощники в `internal/pkg/utils/`.
- Никаких следов ассистента в коде, коммитах и PR.
- Работать от актуального `main` (на момент проверки `8a6a490 tests 61% (#16)`). Ветки `websocket` (Лиза: приглашения, уведомления, операции, миграции `000011`–`000013`) в `main` ещё нет — учитывать при конфликтах.

## Задачи Сейрана

1. Установка иконки и шапки заметки (функциональное требование).
2. Все технические требования бэка: API под `/api/` через nginx, покрытие 60%, CI с тестами и линтером перед деплоем, easyjson.
3. Из требований фронта к нам относятся: раздача статики nginx, HTTP/2, https, кеширование статики.
4. Проверить и довести избранное.

## Результат проверки `main`

| Требование | Статус | Что есть / чего нет |
|---|---|---|
| API на том же домене под `/api/`, через nginx | ✅ | `location /api/ { proxy_pass http://bnn-backend:5458; }` в `nginx.conf` |
| Покрытие 60% | ✅ на грани | ~61% (`make cover`). Любой новый код без тестов уронит ниже 60% |
| CI: деплой автоматически **после тестов и линтера** | ❌ | `.github/workflows/deploy.yml` сразу деплоит по ssh без тестов и линтера. Конфига линтера нет. В триггерах лишняя ветка `develop` |
| CI: при коммите в нужную ветку всё собирается и запускается само | ✅ | деплой делает `git pull`, `docker compose up -d --build` (с миграциями), пересоздаёт nginx |
| easyjson + `make generate` | ❌ | easyjson не подключён |
| Генерированные файлы исключены из покрытия | частично | `Makefile` исключает `/mocks/`, `.gen.go`, `/gen/`; нужно добавить `_easyjson.go` |
| nginx раздаёт статику | ✅ | `root /opt/public`, `location / { try_files $uri $uri/ /index.html; }` |
| https | ✅ | `listen 443 ssl` (Certbot), редирект с 80 |
| HTTP/2 | ✅ | `http2 on;` |
| Кеширование статики | ❌ | нет `expires` / `Cache-Control` для `/assets/` и т.п. Сжатия (gzip) тоже нет |
| Иконка и шапка | ⚠️ частично | поля `header` и `icon` в `CreateNote`/`UpdateNote`, проверки в usecase (`header` ≤ 500 символов без управляющих символов, `icon` — только эмодзи ≤ 16). Загрузки картинки шапки нет; фронт эти поля пока не использует |
| Избранное | ⚠️ работает, но с ошибкой | `POST/DELETE /api/notes/{id}/favorite`, `GET /api/notes/favorites`; есть баг (ниже) и нет тестов usecase/HTTP |

### Найденные проблемы в избранном

- `RemoveFavorite` (HTTP, `internal/pkg/notes/delivery/http/handlers.go`) не переводит `models.ErrNoteNotFound` в `404`: для удалённой или чужой заметки (`CheckAccess` → `ErrNoteNotFound`) вернётся **500**. В спеке `404` описан.
- Тестов на избранное нет в `notes/usecase` и `notes/delivery/http` (есть только в gRPC-обработчике/клиенте и интеграционном тесте коллабораций).
- Остальное корректно: `ON CONFLICT DO NOTHING` (повторное добавление не падает), PK `(user_id, note_id)`, каскадное удаление, список избранного показывает только доступные заметки (свои или как коллаборатора), проверка доступа перед добавлением.

## План

### Шаг 1. Избранное
- `RemoveFavorite`: `ErrNoteNotFound` → `api.RemoveFavorite404Response{}`.
- Тесты: usecase (`AddFavorite`, `RemoveFavorite`, `GetFavorites` с моком repo: успех, нет доступа, ошибка repo), HTTP-обработчики (204/401/404/500), repo через pgxmock для `AddFavorite`/`RemoveFavorite`/`ReadFavorites`.
- По желанию, по договорённости с фронтом: поле `is_favorite` в ответе одной заметки (сейчас фронт берёт список id из `/favorites`).

### Шаг 2. Иконка и шапка заметки
- Сначала уточнить с фронтом, что такое «шапка»: **картинка** (обложка) или выбор цвета/градиента из набора.
- Иконка: уже есть (эмодзи, проверка в `validateIcon`, пустая строка очищает). Проверить сценарий вживую и покрыть тестами.
- Если шапка — картинка (как аватарка):
  - бакет S3 `headers` (по образцу `avatars`: `internal/pkg/auth/repo/s3`, `S3_AVATARS_BUCKET`);
  - `PUT /api/notes/{id}/header` (multipart, jpeg/png/webp, до 5 МБ, проверка типа по содержимому, как у аватарки/вложений) → файл в S3, путь в `notes.header`, старый файл удаляется;
  - `DELETE /api/notes/{id}/header` — убрать шапку;
  - права: owner/editor (как `UpdateNote`), обновлять `updated_at`;
  - nginx: `location /headers/` → S3 (как `/avatars/`);
  - gRPC-метод в notes, клиент, OpenAPI, тесты.
- Если шапка — цвет/пресет: проверка допустимых значений в `validateHeader`.

### Шаг 3. CI: тесты и линтер перед деплоем (6 баллов)
- `.golangci.yml` (golangci-lint v2): разумный набор (`govet`, `errcheck`, `staticcheck`, `unused`, `ineffassign`, `gofmt`/`goimports`), исключить `gen/`, `mocks/`, `*.gen.go`, `*_easyjson.go`. Прогнать локально и исправить замечания.
- `.github/workflows/`: job `lint` (golangci-lint-action), job `test` (`go build ./...`, `go test ./...`, при желании проверка покрытия ≥ 60%), job `deploy` с `needs: [lint, test]` и только для `main` (убрать `develop`). Тесты и линтер — на push и pull request; деплой — только push в `main`.
- Интеграционные тесты с Postgres (`internal/testutil`, тесты WebSocket/notes) — проверить, как они запускаются (сервис Postgres в CI или пропуск без переменной окружения).

### Шаг 4. easyjson (4 балла)
- `go get -tool github.com/mailru/easyjson/easyjson`.
- Генерация для JSON-моделей HTTP: в каждом `internal/pkg/<домен>/delivery/http/api/doc.go` после строки oapi-codegen добавить вторую `//go:generate go tool easyjson -all api.gen.go` (выполняются по порядку), плюс собственные JSON-структуры (`websocket/protocol.go`, `utils/httpjson`, `mcp/format.go`) через `//easyjson:json` и `go:generate` в их пакетах.
- Strict-сервер oapi-codegen кодирует через `encoding/json`, который сам вызывает сгенерированные `MarshalJSON`/`UnmarshalJSON` — менять обработчики не нужно. Проверить, что ответы не изменились (поля, `omitempty`).
- `make generate` (= `go generate ./...`) должен пересобирать всё; в `Makefile` в `cover` добавить `-e '_easyjson.go'`; в CI — проверка, что сгенерированный код актуален (опционально).

### Шаг 5. Кеширование статики (nginx)
- Для файлов сборки с хешем в имени (`/assets/`): `expires 1y;` + `Cache-Control: public, immutable`. Для `index.html` и `sw.js`: `no-cache` (иначе пользователи не получат новую версию).
- **Подвох nginx:** `add_header` внутри `location` отменяет унаследованные `add_header` сервера (CSP, `X-Content-Type-Options`) — их нужно повторить в этом `location` или задавать кеш через `expires`.
- `gzip on;` + `gzip_types` для js/css/json/svg (сжатие при сборке — задача фронта, но gzip на nginx тоже помогает).
- Проверка: `curl -I https://brandnewnotes.ru/assets/<файл>` — заголовки `Cache-Control`, `content-encoding`, `HTTP/2`.

### Шаг 6. Покрытие
- После шагов 1–4 прогнать `make cover`, держать ≥ 60% с запасом.

## Состояние фронта (`main` фронта, `86e4a85`)

- Сборка: `vite build` (`vite.config.mjs`) — JS и CSS минифицируются по умолчанию, файлы в `/assets/` с хешем в имени (удобно для долгого кеша). Плагина оптимизации картинок нет (одна растровая `public/assets/images/background-dark.webp` 169 КБ, SVG не сжимаются).
- Деплой фронта: `.github/workflows/deploy.yaml` — `npm run build` и `rsync dist/ → /opt/public/`.
- Иконка и шапка заметки в интерфейсе не используются.
- Избранное есть: `src/api.ts` (`getFavorites`, `setFavorite` → `POST/DELETE /api/notes/{id}/favorite`), пункт «Избранное» в `src/pages/notes/view.ts`.
- Экспорта в PDF нет.
- Шеринг есть: `src/api.ts` (`getCollaborators`, `addCollaborator`, `removeCollaborator`).
- В `main` фронта влита админка OnlineConf (`apps/onlineconf-admin`) и опрос `/api/onlineconf/runtime` (`src/flux/runtime`), а на бэке OnlineConf откачен: запрос раз в 15 с даёт 404. Загрузку файлов это не ломает (при отсутствии ответа `uploadEnabled` = `true`), но это мусор в консоли и в метриках ошибок.
- `public/sw.js`: `BYPASS_PATHS` уже включает `/grafana/` и `/mcp/`.

## Известные проблемы вокруг (не наши задачи, но мешают)

- Service Worker фронта (`public/sw.js`, `BYPASS_PATHS`) не пропускает `/grafana/` и `/mcp` — переход на `/grafana/` показывает 404 фронта.
- На сервере может стоять старая сборка фронта (хакатон, опрос `/api/onlineconf/runtime` → 404) — фронту передеплоить `main`.
- В `PUT /api/notes/{id}` обязательно `expected_version` (коммит Лизы) — фронт его не отправлял, сохранение давало 400. Проверить актуальное состояние.
