#!/usr/bin/env bash
# Нагрузочное тестирование. Запуск с машины, где стоит k6:
#   VM=ubuntu@<адрес> ./perf_test/run.sh setup    один раз: docker и .env на виртуалке
#   VM=ubuntu@<адрес> ./perf_test/run.sh          чистая база, создание заметок, чтение
#   VM=ubuntu@<адрес> ./perf_test/run.sh read     только чтение на уже заполненной базе
set -euo pipefail
cd "$(dirname "$0")/.."

VM=${VM:?укажите VM=пользователь@адрес}
OUT=perf_test/results
mkdir -p "$OUT"
export OUT="$PWD/$OUT" API="http://${VM#*@}:5458/api"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
export SESSIONS="$TMP/sessions.json"
export NOTES=${NOTES:-100000} VUS=${VUS:-50} READ_TIME=${READ_TIME:-2m}

COMPOSE="docker compose -f docker-compose.yml -f perf_test/docker-compose.yml"

vm() { ssh "$VM" "cd bnn && $*"; }
db() { ssh "$VM" "docker exec -i bnn-postgres psql -U bnn -d bnn -X $*"; }

upload() {
	git ls-files -co --exclude-standard | COPYFILE_DISABLE=1 tar -cz -T - |
		ssh "$VM" "mkdir -p bnn && tar -xz -C bnn"
}

reset() {
	upload
	vm "$COMPOSE down -v --remove-orphans && $COMPOSE up -d --build postgres migrate db-roles s3 auth notes backend"
	until [ "$(curl -s -o /dev/null -w '%{http_code}' "$API/auth/me")" = 401 ]; do sleep 1; done
}

# Во время теста снимаются загрузка CPU и ожидания соединений, после теста — статистика запросов.
measure() {
	db -qc "'SELECT pg_stat_statements_reset()'" >/dev/null
	vm "rm -f /tmp/stop; while [ ! -f /tmp/stop ]; do docker stats --no-stream --format '{{.Name}} {{.CPUPerc}}'; vmstat 1 2 | tail -1 | awk '{print \"idle \" \$15}'; sleep 3; done" >"$TMP/cpu" &
	local cpu=$! code=0
	(sleep "${WAITS_AFTER:-20}" && db -q <perf_test/waits.sql >"$OUT/$1_waits.txt") &
	local waits=$!
	k6 run --quiet "perf_test/$1.js" || code=$?
	vm "touch /tmp/stop"
	wait "$cpu" "$waits"
	awk '{sub("%", "", $2); sum[$1] += $2; n[$1]++}
		END {
			for (c in sum) if (c != "idle") printf "%-14s %.0f%%\n", c, sum[c] / n[c]
			printf "%-14s %.0f%%\n", "вся-ВМ", 100 - sum["idle"] / n["idle"]
		}' "$TMP/cpu" | sort >"$OUT/$1_cpu.txt"
	db <perf_test/stats.sql >"$OUT/$1_sql.txt"
	return "$code"
}

create() {
	MODE=signup k6 run --quiet perf_test/users.js
	measure create
	db -Atc "\"SELECT 'Создано заметок: ' || count(*) FROM notes WHERE header <> ''\"" | tee "$OUT/count.txt"
}

read_notes() {
	db -qc "'VACUUM ANALYZE'"
	MODE=signin k6 run --quiet perf_test/users.js
	measure read
	db <perf_test/explain.sql >"$OUT/read_explain.txt"
}

case "${1:-all}" in
setup)
	upload
	vm ./perf_test/setup_vm.sh
	;;
read) read_notes ;;
all)
	reset
	create
	read_notes
	;;
*)
	echo "команды: setup, read или без аргументов" >&2
	exit 1
	;;
esac
