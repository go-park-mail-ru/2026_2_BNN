# 2026_2_BNN

Backend аналога Notion. Команда BNN.

Развёрнут: **https://brandnewnotes.ru**, документация API: **https://brandnewnotes.ru/swagger/**

## Сервисы

| Сервис | Где | Порт | Метрики | Что делает |
|---|---|---|---|---|
| main | `cmd/main` | HTTP :5458 | :9101 | HTTP API `/api/...`, WebSocket, MCP `/mcp`, экспорт PDF и Markdown |
| auth | `cmd/auth` | gRPC :9001 | :9102 | Пользователи, сессии, 2FA, вход через GitHub, API-токены |
| notes | `cmd/notes` | gRPC :9002 | :9103 | Заметки, блоки, теги, вложения, доступ, приглашения, публичные ссылки |
| assistant | `cmd/assistant` | gRPC :9004 | :9104 | Чат с ассистентом по заметкам |

Сервисы общаются по gRPC через mTLS. Снаружи всё закрыто nginx: фронтенд и API на одном домене, API по пути `/api/`.

## Структура

```text
cmd/                  точки входа сервисов
internal/models/      доменные структуры и ошибки
internal/pkg/<домен>/ interfaces.go, usecase/, repo/, delivery/http, delivery/grpc, client/
internal/pkg/utils/   общие хелперы
docs/openapi.yaml     описание HTTP API, по нему генерируется сервер
proto/                gRPC-контракты
migrations/           миграции golang-migrate
monitoring/           Prometheus и дашборд Grafana
nginx.conf            прокси, HTTPS, HTTP/2, лимиты запросов
```

## Запуск

Нужны Go 1.26.5 или новее и Docker.

```bash
git clone https://github.com/go-park-mail-ru/2026_2_BNN.git
cd 2026_2_BNN
cp .env.example .env
```

В `.env` заполнить секреты. Пароли можно сгенерировать: `openssl rand -hex 16`, для `JWT_SECRET` — `openssl rand -hex 32`.

Для mTLS в `certs/` должны лежать `ca.crt` и папки `auth`, `notes`, `assistant`, `backend` с `tls.crt` и `tls.key` каждого сервиса.

```bash
docker compose up -d --build
```

## Проверка

```bash
make generate
make test
make cover
golangci-lint run ./...
```

`make generate` запускает `go generate ./...`: моки (mockgen), сервер и модели по OpenAPI (oapi-codegen), easyjson и gRPC-код.
`make cover` считает покрытие без сгенерированного кода.

Интеграционные тесты на Postgres запускаются, если задана переменная `BNN_TEST_DATABASE_URL`.

## Деплой

Push в `main` или `websocket` запускает GitHub Actions: сначала линтер и тесты, после успешного прогона сервер сам забирает код и выполняет `docker compose up -d --build`. Миграции применяет контейнер `migrate`.
