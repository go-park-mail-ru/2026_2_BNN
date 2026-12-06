#!/usr/bin/env bash
# Проверки из postgres/README.md. Запуск из корня проекта: ./postgres/demo.sh <команда>
set -euo pipefail

set -a
. ./.env
set +a

PG=${PG_CONTAINER:-bnn-postgres}
API=${API:-http://localhost:5458/api}
LOGS=/var/lib/postgresql/data/log

admin() { docker exec -i "$PG" psql -U bnn -d bnn "$@"; }
notes() { docker exec -i -e PGPASSWORD="$NOTES_DB_PASSWORD" "$PG" psql -h 127.0.0.1 -U bnn_notes -d bnn "$@"; }

# Пользователь для запросов к API: cookie в $JAR, CSRF-токен в $CSRF.
login() {
	JAR=$(mktemp)
	curl -s -o /dev/null -c "$JAR" -H 'Content-Type: application/json' \
		-X POST "$API/auth/signup" -d "{\"login\":\"demo$RANDOM\",\"password\":\"password123\"}"
	CSRF=$(awk '$6=="bnn_csrf"{print $7}' "$JAR")
}
api() { curl -s -b "$JAR" -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' "$@"; }

case "${1:-}" in
roles)
	admin -c "SELECT usename, application_name, state, count(*) FROM pg_stat_activity
	          WHERE usename LIKE 'bnn_%' GROUP BY 1, 2, 3 ORDER BY 1, 2, 3"
	admin -c "SELECT rolname, rolsuper, rolcreaterole, rolcreatedb, rolconnlimit, rolconfig
	          FROM pg_roles WHERE rolname LIKE 'bnn_%'"
	notes -c "SELECT current_user" -c "DELETE FROM users" || true
	;;
injection)
	login
	echo "логин с кавычкой (валидация):"
	curl -s -o /dev/null -w "%{http_code}\n" -H 'Content-Type: application/json' \
		-X POST "$API/auth/signup" -d "{\"login\":\"o'reilly\",\"password\":\"password123\"}"
	echo "вход с x' OR '1'='1:"
	curl -s -o /dev/null -w "%{http_code}\n" -H 'Content-Type: application/json' \
		-X POST "$API/auth/signin" -d "{\"login\":\"x' OR '1'='1\",\"password\":\"password123\"}"
	echo "тег и заметка с SQL в значении:"
	api -o /dev/null -w "%{http_code}\n" -X POST "$API/tags" -d "{\"name\":\"x'); DROP TABLE tags; --\",\"color\":\"#FF880080\"}"
	api -o /dev/null -w "%{http_code}\n" -X POST "$API/notes" -d "{\"title\":\"O'Reilly'; DELETE FROM notes; --\"}"
	admin -c "SELECT name FROM tags WHERE name LIKE '%DROP%'" \
		-c "SELECT title FROM notes WHERE title LIKE '%DELETE%'" \
		-c "SELECT to_regclass('tags') AS tags, (SELECT count(*) FROM notes) AS notes" \
		-c "SELECT query FROM pg_stat_statements WHERE query LIKE 'INSERT INTO tags%' OR query LIKE '%FROM users%WHERE login%'"
	;;
load)
	login
	cookie=$(sed 's/^#HttpOnly_//' "$JAR" | awk '$1 !~ /^#/ && NF >= 7 {printf "%s=%s; ", $6, $7}')
	ab -q -n 20000 -c 80 -H "Cookie: $cookie" "$API/notes/all?limit=10" > /tmp/bnn-ab.txt &
	sleep 3
	admin -c "SELECT usename, application_name, state, count(*) FROM pg_stat_activity
	          WHERE usename LIKE 'bnn_%' GROUP BY 1, 2, 3 ORDER BY 1, 2, 3"
	wait
	grep -E "Complete requests|Failed requests|Requests per second" /tmp/bnn-ab.txt
	;;
statement-timeout)
	notes -c "SHOW statement_timeout" -c "SHOW lock_timeout" -c "\timing on" -c "SELECT pg_sleep(3)" || true
	;;
lock-timeout)
	login
	id=$(api -X POST "$API/notes" -d '{"title":"lock"}' | sed -E 's/.*"id":"([^"]+)".*/\1/')
	admin -c "BEGIN" -c "SELECT id FROM notes WHERE id = '$id' FOR UPDATE" -c "SELECT pg_sleep(4)" -c "COMMIT" > /dev/null &
	sleep 1
	api -o /dev/null -w "PUT во время блокировки: %{http_code} за %{time_total} с\n" \
		-X PUT "$API/notes/$id" -d '{"title":"x","expected_version":1,"blocks":[]}'
	wait
	api -o /dev/null -w "PUT после: %{http_code}\n" \
		-X PUT "$API/notes/$id" -d '{"title":"x","expected_version":1,"blocks":[]}'
	;;
slow)
	notes -c "SELECT n.id, pg_sleep(0.6) FROM notes n JOIN blocks b ON b.note_id = n.id LIMIT 1" > /dev/null
	docker exec "$PG" sh -c "tail -n 40 $LOGS/postgresql-*.log" | grep -v "connection\|disconnection"
	;;
errors)
	docker exec "$PG" sh -c "grep -h -A1 'ERROR' $LOGS/postgresql-*.log | tail -n 20"
	;;
stats)
	admin -c "SELECT calls, round(mean_exec_time::numeric, 2) AS mean_ms, left(regexp_replace(query, '\s+', ' ', 'g'), 90) AS query
	          FROM pg_stat_statements ORDER BY calls DESC LIMIT 15"
	;;
pgbadger)
	rm -rf pglogs
	docker cp "$PG:$LOGS" pglogs
	pgbadger --prefix '%t [%p]: user=%u,db=%d,app=%a,client=%h ' -o pgbadger.html pglogs/postgresql-*.log
	echo "отчёт: pgbadger.html"
	;;
*)
	echo "команды: roles injection load statement-timeout lock-timeout slow errors stats pgbadger"
	exit 1
	;;
esac
