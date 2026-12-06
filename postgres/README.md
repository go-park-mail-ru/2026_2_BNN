# PostgreSQL: настройка и проверки

## Окружение

- PostgreSQL 17, образ `postgres:17-alpine`.
- Go 1.26, драйвер pgx v5.11, пул `pgxpool`. ORM и SQL-билдеров нет.
- Всё запускается через docker compose на одном сервере. Приложение и БД в одной docker-сети, порт БД проброшен только на `127.0.0.1`.
- К БД подключаются:

| Сервис | Экземпляров | Соединений |
|---|---|---|
| auth | 1 | пул 5 |
| notes | 1 | пул 10 + 1 соединение `LISTEN` |
| migrate, db-roles | при запуске | по 1 |

  Шлюз `backend` в БД не ходит, он обращается к auth и notes по gRPC.
- Операции: регистрация, вход, сессии, API-токены (auth); заметки с блоками, теги, избранное, участники, вложения (notes); уведомления об изменениях заметок через `LISTEN/NOTIFY`.
- Время ответа. Реальных требований нет, это предположения:
  - чтение и простые операции — до 300 мс;
  - сохранение заметки с блоками — до 1 с;
  - нагрузка — до 100 запросов в секунду.

## Файлы

```text
postgres/config/postgresql.conf   базовый конфиг, подключает conf.d через include_dir
postgres/config/conf.d/bnn.conf   настройки проекта
postgres/config/pg_hba.conf       правила доступа
postgres/roles.sql                роли сервисов и права
postgres/extensions.sql           pg_stat_statements
postgres/demo.sh                  проверки
migrations/000011_*               create_welcome_note с правами владельца
monitoring/                       prometheus, grafana
```

`postgres/config` монтируется в контейнер в `/etc/postgresql`. Postgres запускается с параметрами `-c config_file=/etc/postgresql/postgresql.conf -c hba_file=/etc/postgresql/pg_hba.conf` (см. `docker-compose.yml`).

## Запуск

```bash
cp .env.example .env
docker compose up -d --build
```

В `.env` заполнить все `replace-me`, в том числе `AUTH_DB_PASSWORD` и `NOTES_DB_PASSWORD`. Файл `.env` в git не попадает, пароли передаются в контейнеры через переменные окружения.

Порядок запуска:
1. postgres;
2. migrate — под администратором `bnn`;
3. db-roles — `extensions.sql` и `roles.sql` под `bnn`;
4. auth и notes;
5. backend.

Проверить, что настройки применились:

```bash
docker exec bnn-postgres psql -U bnn -d bnn -c "SHOW config_file" -c "SHOW hba_file" -c "SELECT name, setting, sourcefile FROM pg_settings WHERE sourcefile LIKE '%bnn.conf' ORDER BY name"
```

Параметры, которые требуют перезапуска (`max_connections`, `shared_preload_libraries`, `logging_collector`), применяются через `docker compose restart postgres`, после этого их нужно снова проверить через `SHOW`.

## Роли

| Роль | Кто использует | Таблицы |
|---|---|---|
| `bnn` | миграции, db-roles, администратор | суперпользователь из образа |
| `bnn_auth` | auth | `users`, `refresh_tokens`, `api_tokens` |
| `bnn_notes` | notes | `notes`, `blocks`, `attachments`, `favorite`, `note_collaborators`, `tags`, `note_tags` |

- **Атрибуты.** У ролей сервисов нет `SUPERUSER`, `CREATEDB`, `CREATEROLE`, `REPLICATION` и `BYPASSRLS`, и они не состоят в других ролях.
- **Доступ к базе и схеме.** На базу выдан только `CONNECT`, на схему `public` — только `USAGE`, создавать объекты нельзя.
- **Таблицы.** Выдаются только операции, которые есть в запросах сервиса. `UPDATE` — только на столбцы, которые сервис меняет. Последовательностей нет, ключи — UUID.
- **Блокировки строк.** `FOR UPDATE` и `FOR KEY SHARE` требуют `UPDATE` хотя бы на один столбец. Для `notes` и `tags` он уже есть.
- **Приветственная заметка.** Её создаёт триггер на `users`, то есть он срабатывает под `bnn_auth`. Миграция 000011 делает функцию `SECURITY DEFINER`, чтобы `bnn_auth` не нужны были права на `notes` и `blocks`.
- **Каскадное удаление и проверки внешних ключей** выполняются от владельца таблиц, отдельные права для них не нужны.
- **Новые таблицы.** После миграции нужно добавить `GRANT` в `roles.sql`. Сервис db-roles запускается при каждом `docker compose up` и выдаёт права заново по списку.
- **Ограничение соединений.** `CONNECTION LIMIT`: `bnn_auth` — 7 (пул 5 + 2 для ручных проверок), `bnn_notes` — 13 (пул 10 + `LISTEN` + 2).

```bash
./postgres/demo.sh roles
```

Команда показывает соединения сервисов в `pg_stat_activity`, атрибуты ролей, `current_user` и отказ `permission denied for table users` на `DELETE FROM users` под ролью `bnn_notes`.

## SQL-инъекции

- Весь SQL — константы: `.sql`-файлы через `go:embed` и строковые литералы в `repo.go`. Значения передаются параметрами `$1..$n`.
- pgx использует extended protocol: текст запроса отправляется в `Parse`, значения — отдельно в `Bind`. Поэтому значение не может изменить структуру запроса.
- По умолчанию pgx кеширует подготовленные запросы на каждом соединении (`QueryExecModeCacheStatement`).
- Имена таблиц и столбцов и направление сортировки от пользователя не зависят.
- Валидация входных данных:
  - логин — `^[a-zA-Z0-9_.-]+$`, длина и пароль проверяются;
  - длина заголовка и названия тега, цвет тега;
  - `limit` и `offset`;
  - UUID в путях проверяет oapi-codegen.

```bash
./postgres/demo.sh injection
```

Что показывает команда:
- логин `o'reilly` отклоняется валидацией — 400;
- вход с `x' OR '1'='1` возвращает 401;
- тег `x'); DROP TABLE tags; --` и заметка `O'Reilly'; DELETE FROM notes; --` сохраняются как обычный текст;
- в `pg_stat_statements` в тексте запросов только `$1`, `$2` и т. д.

## Пул и соединения

Настройки пула лежат в `internal/pkg/database/pool.go`. Размер пула задаётся в `cmd/auth/main.go` (5) и `cmd/notes/main.go` (10). Пул создаётся один раз при старте сервиса.

| Параметр | Значение | Почему |
|---|---|---|
| `MaxConns` | auth 5, notes 10 | см. ниже |
| `MinConns` | 2 | первые запросы после простоя не ждут подключения |
| `MaxConnLifetime` | 30 мин, разброс 5 мин | соединения обновляются постепенно, а не все сразу |
| `MaxConnIdleTime` | 5 мин | лишние соединения после пика закрываются |
| `HealthCheckPeriod` | 1 мин | битые соединения отсеиваются заранее |

**Размер пула.** Оценка: число занятых соединений ≈ RPS × время запроса в БД.
- auth на каждый запрос к API проверяет сессию — около 1–2 мс. При 100 RPS это меньше одного соединения.
- notes выполняет транзакции из нескольких операторов — 10–20 мс, то есть около двух соединений.
- Пулы 5 и 10 дают запас в 5 раз и больше.
- Больше активных соединений, чем примерно удвоенное число ядер, Postgres быстрее не обработает.

**Когда пул занят.** `Acquire` ставит запрос в очередь. Отдельного таймаута ожидания в pgxpool нет: ожидание ограничено контекстом запроса.
- Шлюз задаёт каждому запросу к API дедлайн 5 с (`requestTimeout` в `cmd/main/main.go`, middleware `RequestTimeout`).
- Дедлайн передаётся в gRPC-вызовы, оттуда — в контекст auth и notes.
- Когда дедлайн истекает, клиент получает 503 с `Retry-After: 1`.
- WebSocket дедлайн не получает.

**Расчёт `max_connections`:**

| Кто | Соединений |
|---|---|
| `bnn_auth` (`CONNECTION LIMIT`) | 7 |
| `bnn_notes` (`CONNECTION LIMIT`) | 13 |
| migrate и db-roles | 2 |
| администратор: psql, pgBadger, проверки | 5 |
| `superuser_reserved_connections` | 3 |
| **Итого, `max_connections`** | **30** |

Каждый новый экземпляр notes добавляет 11 соединений, auth — 5. При масштабировании нужно поднять `CONNECTION LIMIT` и `max_connections`.

```bash
./postgres/demo.sh load
```

Команда запускает 20000 запросов в 80 потоков через `ab` и показывает `pg_stat_activity` во время нагрузки: auth держит не больше 5 соединений, notes — не больше 10 плюс `LISTEN`. Метрики пула есть в Grafana: строка «Пул соединений БД».

## Сеть

**`listen_addresses = '*'`.** Внутри контейнера есть только `lo` и интерфейс сети compose. Адрес контейнера Docker назначает при создании, заранее он неизвестен. Наружу порт проброшен только на `127.0.0.1:5432`, nginx до БД запросы не проксирует.

`pg_hba.conf`:

| Тип | База | Роль | Адрес | Метод |
|---|---|---|---|---|
| local | all | bnn | — | trust |
| local | all | all | — | reject |
| host | all | bnn | samenet | scram-sha-256 |
| host | bnn | bnn_auth, bnn_notes | samenet | scram-sha-256 |
| host | all | all | all | reject |

- `samenet` — подсети интерфейсов самого сервера, то есть сеть compose и `lo`. Подключения с хоста через проброшенный порт приходят с адреса шлюза этой сети.
- `trust` разрешён только для сокета внутри контейнера и только для `bnn`: это healthcheck, `docker exec` и инициализация образа.

```bash
docker exec bnn-postgres psql -U bnn -d bnn -c "SELECT line_number, type, database, user_name, address, auth_method FROM pg_hba_file_rules"
```

## Таймауты

Таймауты заданы на ролях в `roles.sql`, поэтому действуют для каждого нового соединения пула и для `LISTEN`.

| Параметр | Значение | Почему |
|---|---|---|
| `statement_timeout` | 2 с | операторы приложения выполняются за миллисекунды. 2 с — вдвое больше допустимого времени сохранения заметки, всё, что дольше, считается ошибкой |
| `lock_timeout` | 1 с | записи в одну заметку сериализуются блокировкой строки `notes`. Ждать дольше 1 с смысла нет, клиент повторит запрос |
| `idle_in_transaction_session_timeout` | 10 с | приложение не держит транзакции открытыми между запросами |

- `idle_session_timeout` не задан: он закрыл бы соединение `LISTEN`.
- Исключение — миграции и db-roles: они работают под `bnn`, на него эти ограничения не распространяются.

**Как приложение обрабатывает ошибки таймаута.**
1. Коды 57014 (`statement_timeout`) и 55P03 (`lock_timeout`), а также истёкший дедлайн распознаёт `database.IsTimeout`.
2. В `grpcerr` такие ошибки превращаются в `codes.Unavailable`.
3. Шлюз отвечает 503 с `Retry-After: 1` (`internal/pkg/utils/httpjson`).
4. Транзакция откатывается.

```bash
./postgres/demo.sh statement-timeout
```

Показывает `SHOW statement_timeout` и `SHOW lock_timeout` под `bnn_notes`, после чего `pg_sleep(3)` прерывается через 2 с.

```bash
./postgres/demo.sh lock-timeout
```

Администратор держит `FOR UPDATE` на заметке, `PUT /notes/{id}` в это время получает 503 примерно через 1 с, а после снятия блокировки — 200.

## Логи и диагностика

| Параметр | Значение | Почему |
|---|---|---|
| `logging_collector` | on | логи в файлах внутри `/var/lib/postgresql/data/log` |
| `log_filename` | `postgresql-%a.log` | один файл на день недели |
| `log_rotation_age`, `log_truncate_on_rotation` | 1d, on | новый файл раз в сутки, через неделю перезаписывается: хранится 7 дней, объём ограничен |
| `log_line_prefix` | `%t [%p]: user=%u,db=%d,app=%a,client=%h ` | формат, который разбирает pgBadger |
| `lc_messages` | C | сообщения на английском для pgBadger |
| `log_min_error_statement` | error | ошибки пишутся вместе с текстом запроса |
| `log_min_duration_statement` | 200 мс | меньше бюджета в 300 мс: в лог попадает оператор, который съел большую часть времени ответа |
| `log_parameter_max_length` | 0 | значения параметров не пишутся, среди них хеши паролей и токенов |
| `log_lock_waits`, `log_temp_files`, `log_checkpoints`, `log_connections`, `log_disconnections` | on / 0 | ожидания блокировок, временные файлы и подключения для отчёта |
| `shared_preload_libraries` | `pg_stat_statements,auto_explain` | |
| `pg_stat_statements.track` | top | статистика по запросам приложения |
| `auto_explain.log_min_duration` | 500 мс | выше порога медленного лога: планы пишутся только для действительно долгих запросов |
| `auto_explain.log_analyze`, `log_timing` | on, off | реальное число строк без накладных расходов на замер времени каждого узла |
| `auto_explain.log_buffers` | on | чтение страниц из кеша и с диска |
| `auto_explain.sample_rate` | 1 | нагрузка небольшая, поэтому пишутся все запросы выше порога |

```bash
./postgres/demo.sh errors
./postgres/demo.sh slow
./postgres/demo.sh stats
```

- `errors` — записи об ошибках из лога;
- `slow` — запрос под `bnn_notes` длиной 600 мс: в логе появляются `duration` и план от `auto_explain`;
- `stats` — `pg_stat_statements`.

### pgBadger

Версия 13.4. Установка: `brew install pgbadger` или `apt install pgbadger`.

```bash
./postgres/demo.sh pgbadger
```

Команда копирует логи из контейнера в `pglogs/` и выполняет:

```bash
pgbadger --prefix '%t [%p]: user=%u,db=%d,app=%a,client=%h ' -o pgbadger.html pglogs/postgresql-*.log
```

`pglogs/` и `pgbadger.html` в git не попадают.

## Мониторинг

Prometheus (`127.0.0.1:9090`), Grafana (`127.0.0.1:3001/grafana`, логин и пароль из `.env`), node_exporter, cAdvisor. Дашборд «BNN» — `monitoring/grafana/dashboards/bnn.json`.

```bash
docker compose up -d prometheus grafana node_exporter cadvisor
```

| Метрика | Где на дашборде | Единицы |
|---|---|---|
| CPU каждого сервиса и БД | Контейнеры (cAdvisor) → CPU по контейнерам | доля ядра, 1 = 100% |
| RAM каждого сервиса и БД | Контейнеры → Память по контейнерам | байты |
| Входящий и исходящий трафик | Контейнеры → Сеть: входящий / исходящий трафик | байт/с |
| RPS | main (HTTP) → Хиты: запросы в секунду | запросов/с |
| Пул соединений | Пул соединений БД | соединения |

- CPU и RSS Go-процессов есть также в строке «Go runtime сервисов», сервер целиком — в строках node_exporter.
- cAdvisor получает список контейнеров через `docker.sock` и `containerd.sock`, оба смонтированы в `docker-compose.yml`.

Чтобы увидеть изменения на графиках, нужно запустить нагрузку `./postgres/demo.sh load`.
