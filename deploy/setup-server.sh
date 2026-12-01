#!/usr/bin/env bash
# Одноразове налаштування чистого сервера Ubuntu 24.04 під деплой Тамагочі.
# Запуск від root:  bash setup-server.sh "<публічний SSH-ключ для GitHub Actions>"
#
# Що робить:
#   1. оновлює систему і вмикає автоматичні оновлення безпеки;
#   2. ставить Docker Engine і Compose з офіційного репозиторію Docker;
#   3. створює користувача deploy, під яким GitHub Actions заходить по SSH;
#   4. створює /opt/tamagochi для docker-compose.yml і .env;
#   5. вмикає фаєрвол: відкриті лише SSH, 80 і 443.
set -euo pipefail

DEPLOY_KEY="${1:?usage: bash setup-server.sh '<ssh public key>'}"

export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get -y upgrade
apt-get install -y ca-certificates curl ufw fail2ban unattended-upgrades

# Docker Engine + Compose plugin
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
. /etc/os-release
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu ${VERSION_CODENAME} stable" \
  > /etc/apt/sources.list.d/docker.list
apt-get update
apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
systemctl enable --now docker

# Користувач для деплою. Група docker дає права, рівні root, тож ключ тримаємо лише в секретах GitHub.
if ! id deploy >/dev/null 2>&1; then
  adduser --disabled-password --gecos "" deploy
fi
usermod -aG docker deploy
install -d -m 700 -o deploy -g deploy /home/deploy/.ssh
touch /home/deploy/.ssh/authorized_keys
grep -qxF "$DEPLOY_KEY" /home/deploy/.ssh/authorized_keys || echo "$DEPLOY_KEY" >> /home/deploy/.ssh/authorized_keys
chown deploy:deploy /home/deploy/.ssh/authorized_keys
chmod 600 /home/deploy/.ssh/authorized_keys

install -d -m 750 -o deploy -g deploy /opt/tamagochi

# Фаєрвол. Docker сам відкриває опубліковані порти (у нас лише 80/443 у Caddy).
ufw allow OpenSSH
ufw allow 80/tcp
ufw allow 443/tcp
ufw allow 443/udp
ufw --force enable

echo
echo "Готово. Далі:"
echo "  1. скопіюйте deploy/.env.production.example у /opt/tamagochi/.env і заповніть;"
echo "  2. додайте секрети в GitHub (див. README, розділ «Деплой»);"
echo "  3. запустіть workflow Deploy."