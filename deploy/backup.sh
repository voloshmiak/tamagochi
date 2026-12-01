#!/bin/sh
# Щоденний бекап PostgreSQL (NFR-REL-02): RPO 24 год, зберігаємо 7 днів.
# Працює в контейнері backup (образ postgres:17-alpine, див. docker-compose.prod.yml).
#
#   backup.sh            — планувальник: бекап щодня о BACKUP_AT (UTC) + одразу, якщо свіжого бекапу немає
#   backup.sh now [мітка] — разовий бекап, напр. перед відновленням (у ротацію 7 днів не входить)
#   backup.sh fresh      — healthcheck: чи є перевірений бекап, молодший за 25 год
#
# Кожен бекап одразу перевіряється відновленням у тимчасову базу. Файл з'являється в /backups
# лише після успішної перевірки, тож у теці не буває недописаних чи битих дампів.
set -eu

BACKUP_DIR=${BACKUP_DIR:-/backups}
BACKUP_AT=${BACKUP_AT:-02:30}
BACKUP_KEEP=${BACKUP_KEEP:-7}
CHECK_DB=tamagochi_restore_check_$$ # своя база на кожен процес: ручний бекап не заважає плановому

umask 077 # у дампі email і хеші паролів: файли читає лише власник

log() { echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) backup: $*"; }

# fresh: чи є щоденний бекап, молодший за 25 год (24 год RPO + запас на сам бекап)
fresh() {
  find "$BACKUP_DIR" -maxdepth 1 -name 'daily-*.dump' -mmin -1500 | grep -q .
}

# verify FILE: відновлює дамп у тимчасову базу і рахує гравців
verify() {
  dropdb --if-exists "$CHECK_DB" 2>/dev/null
  createdb "$CHECK_DB"
  if ! pg_restore --no-owner --exit-on-error -d "$CHECK_DB" "$1"; then
    dropdb --if-exists "$CHECK_DB"
    return 1
  fi
  users=$(psql -d "$CHECK_DB" -tAc 'SELECT count(*) FROM users')
  pets=$(psql -d "$CHECK_DB" -tAc 'SELECT count(*) FROM pets')
  dropdb "$CHECK_DB"
  log "restore check ok: users=$users pets=$pets"
}

# backup PREFIX: дамп -> перевірка -> перейменування в готовий файл
backup() {
  file="$BACKUP_DIR/$1-$(date -u +%Y-%m-%dT%H%M%SZ).dump"
  tmp="$file.part"
  log "start $file"
  if ! pg_dump --format=custom --file="$tmp"; then
    rm -f "$tmp"
    return 1
  fi
  if ! verify "$tmp"; then
    rm -f "$tmp"
    return 1
  fi
  mv "$tmp" "$file"
  log "done $file ($(du -h "$file" | cut -f1))"
}

# prune: лишаємо BACKUP_KEEP найновіших щоденних бекапів.
# Рахуємо файли, а не дні: якщо бекапи кілька днів падали, старі копії не зникнуть.
prune() {
  ls -1t "$BACKUP_DIR"/daily-*.dump 2>/dev/null | tail -n +"$((BACKUP_KEEP + 1))" | while read -r old; do
    rm -f "$old"
    log "removed $old"
  done
  # разові бекапи (now) теж живуть 7 днів
  find "$BACKUP_DIR" -maxdepth 1 -name '*.dump' ! -name 'daily-*' -mtime +"$BACKUP_KEEP" -print -delete | while read -r old; do
    log "removed $old"
  done
}

daily() {
  until backup daily; do
    log "failed, retry in 10 min"
    sleep 600
  done
  prune
}

# seconds_until_next: скільки секунд до наступного BACKUP_AT за UTC
seconds_until_next() {
  h=${BACKUP_AT%%:*}
  m=${BACKUP_AT#*:}
  h=${h#0}
  m=${m#0}
  now=$(date -u +%s)
  wait=$(((h * 3600 + m * 60 - now % 86400 + 86400) % 86400))
  [ "$wait" -eq 0 ] && wait=86400
  echo "$wait"
}

mkdir -p "$BACKUP_DIR"

case "${1:-schedule}" in
  fresh)
    fresh
    ;;
  now)
    backup "${2:-manual}"
    ;;
  schedule)
    rm -f "$BACKUP_DIR"/*.part # недописане після аварійної зупинки
    log "schedule: every day at $BACKUP_AT UTC, keep $BACKUP_KEEP daily backups in $BACKUP_DIR"
    fresh || daily
    while true; do
      wait=$(seconds_until_next)
      log "next backup in $((wait / 3600)) h $((wait % 3600 / 60)) min"
      sleep "$wait"
      daily
    done
    ;;
  *)
    echo "usage: backup.sh [schedule|now [label]|fresh]" >&2
    exit 2
    ;;
esac