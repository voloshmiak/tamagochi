#!/usr/bin/env bash
# Відновлення бази з бекапу (NFR-REL-02, RTO 4 год). Запуск на сервері:
#   sudo bash /opt/tamagochi/restore.sh                          — список бекапів
#   sudo bash /opt/tamagochi/restore.sh backups/daily-....dump   — відновити з файлу
#
# Порядок: свіжий бекап поточного стану (на випадок, якщо відновили не той файл) →
# зупинка api і pet-engine → перестворення бази з дампу → запуск і перевірка healthcheck-ів.
set -euo pipefail
cd "$(dirname "$0")"

if [ $# -eq 0 ]; then
  echo "Бекапи (найновіші зверху):"
  ls -lht backups/*.dump
  echo
  echo "Відновлення: sudo bash $0 backups/<файл>.dump"
  exit 0
fi

file="$1"
[ -f "$file" ] || { echo "немає файлу $file" >&2; exit 1; }

echo "Базу tamagochi буде ЗАМІНЕНО вмістом $file."
read -r -p "Продовжити? Введіть yes: " answer
[ "$answer" = "yes" ] || { echo "скасовано"; exit 1; }

start=$(date +%s)

echo "==> бекап поточного стану"
docker compose exec -T backup sh /usr/local/bin/backup.sh now pre-restore

echo "==> зупинка api і pet-engine"
docker compose stop api pet-engine

echo "==> відновлення з $file"
docker compose exec -T postgres dropdb -U tamagochi --if-exists --force tamagochi
docker compose exec -T postgres createdb -U tamagochi tamagochi
docker compose exec -T postgres pg_restore -U tamagochi -d tamagochi --no-owner --exit-on-error < "$file"
docker compose exec -T postgres psql -U tamagochi -d tamagochi -tAc \
  "SELECT 'users=' || (SELECT count(*) FROM users) || ' pets=' || (SELECT count(*) FROM pets)"

echo "==> запуск"
docker compose up -d --wait --wait-timeout 180

echo "Готово за $(( $(date +%s) - start )) с."