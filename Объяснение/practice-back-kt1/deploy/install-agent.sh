#!/bin/bash
# Установка АГЕНТА на любой хост кластера. Запуск: sudo bash install-agent.sh <IP контроллера>
# Пример: sudo bash install-agent.sh 172.26.135.182
# На vm1 (где сам контроллер) передаём 127.0.0.1.
set -e

# $1 — первый аргумент командной строки.
CONTROLLER_IP=$1
INSTALL_DIRECTORY=/opt/cluster

# Без IP контроллера агенту некуда регистрироваться и неоткуда качать бинарники.
if [ -z "$CONTROLLER_IP" ]; then
  echo "укажите IP контроллера: install-agent.sh 10.0.0.1"
  exit 1
fi

# Остановить старую версию агента, иначе cp упадёт с «Text file busy» (файл занят работающей программой).
systemctl stop agent 2>/dev/null || true
mkdir -p $INSTALL_DIRECTORY
cp agent $INSTALL_DIRECTORY/
chmod +x $INSTALL_DIRECTORY/agent
# Удаляем ранее скачанные бинарники сервисов — при переустановке агент скачает свежую версию.
rm -rf $INSTALL_DIRECTORY/agent-data

# sed подставляет настоящий адрес контроллера вместо заглушки CONTROLLER_URL_VALUE в шаблоне службы.
sed "s|CONTROLLER_URL_VALUE|http://$CONTROLLER_IP:8080|" agent.service > /etc/systemd/system/agent.service
systemctl daemon-reload
systemctl enable agent
# restart агента убивает и все его реплики (они его дочерние процессы) — контроллер поднимет новые.
systemctl restart agent

# FIREWALL агента: снаружи открыт только SSH, а к агенту (9000) и репликам (случайные порты)
# можно ходить ТОЛЬКО с IP контроллера. Поэтому с Windows напрямую к агенту не достучаться.
ufw allow 22/tcp
ufw allow from $CONTROLLER_IP
ufw default deny incoming
ufw --force enable

echo "агент установлен, контроллер: $CONTROLLER_IP"
