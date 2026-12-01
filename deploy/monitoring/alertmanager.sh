#!/bin/sh
# Alertmanager (NFR-MNT-05): збирає конфіг зі змінних середовища й запускається.
# Канали (можна обидва, можна жоден — тоді алерти видно лише у вебінтерфейсі й Grafana):
#   email:    ALERT_EMAIL_TO, ALERT_SMTP_ADDR (host:port), ALERT_SMTP_FROM,
#             ALERT_SMTP_USERNAME, ALERT_SMTP_PASSWORD, ALERT_SMTP_REQUIRE_TLS (true/false)
#   Telegram: TELEGRAM_BOT_TOKEN, TELEGRAM_CHAT_ID
# Локально листи йдуть у Mailpit (http://localhost:8025).
set -eu

CONF=/tmp/alertmanager.yml
{
  echo "route:"
  echo "  receiver: team"
  echo "  group_by: [alertname]"
  echo "  group_wait: 30s"
  echo "  group_interval: 5m"
  echo "  repeat_interval: 4h"
  echo "receivers:"
  echo "  - name: team"
  if [ -n "${ALERT_EMAIL_TO:-}" ] && [ -n "${ALERT_SMTP_ADDR:-}" ]; then
    echo "    email_configs:"
    echo "      - to: \"${ALERT_EMAIL_TO}\""
    echo "        from: \"${ALERT_SMTP_FROM:-Tamagochi alerts <alerts@tamagochi.local>}\""
    echo "        smarthost: \"${ALERT_SMTP_ADDR}\""
    if [ -n "${ALERT_SMTP_USERNAME:-}" ]; then
      echo "        auth_username: \"${ALERT_SMTP_USERNAME}\""
      echo "        auth_password: \"${ALERT_SMTP_PASSWORD:-}\""
    fi
    echo "        require_tls: ${ALERT_SMTP_REQUIRE_TLS:-true}"
    echo "        send_resolved: true"
  fi
  if [ -n "${TELEGRAM_BOT_TOKEN:-}" ] && [ -n "${TELEGRAM_CHAT_ID:-}" ]; then
    echo "    telegram_configs:"
    echo "      - bot_token: \"${TELEGRAM_BOT_TOKEN}\""
    echo "        chat_id: ${TELEGRAM_CHAT_ID}"
    echo "        send_resolved: true"
  fi
} > "$CONF"

if ! grep -q "_configs:" "$CONF"; then
  echo "alertmanager: no ALERT_EMAIL_TO/ALERT_SMTP_ADDR or TELEGRAM_* set, alerts are only visible in the UI" >&2
fi

exec /bin/alertmanager --config.file="$CONF" --storage.path=/alertmanager "$@"
