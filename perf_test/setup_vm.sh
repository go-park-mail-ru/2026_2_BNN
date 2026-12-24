#!/usr/bin/env bash
# Готовит чистую Ubuntu: docker и .env со случайными паролями. Вызывается из run.sh setup.
set -euo pipefail
cd "$(dirname "$0")/.."

if ! command -v docker >/dev/null; then
	sudo apt-get update -q
	sudo apt-get install -yq docker.io docker-compose-v2 docker-buildx
	sudo usermod -aG docker "$USER"
fi

if [ ! -f .env ]; then
	while IFS= read -r line || [ -n "$line" ]; do
		case "$line" in
		\#*) ;;
		*=replace-me*) line="${line%%=*}=$(openssl rand -hex 16)" ;;
		esac
		printf '%s\n' "$line"
	done <.env.example >.env
fi
