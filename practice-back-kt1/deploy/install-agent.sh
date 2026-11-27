#!/bin/bash
set -e

CONTROLLER_IP=$1
INSTALL_DIRECTORY=/opt/cluster

if [ -z "$CONTROLLER_IP" ]; then
  echo "укажите IP контроллера: install-agent.sh 10.0.0.1"
  exit 1
fi

systemctl stop agent 2>/dev/null || true
mkdir -p $INSTALL_DIRECTORY
cp agent $INSTALL_DIRECTORY/
chmod +x $INSTALL_DIRECTORY/agent
rm -rf $INSTALL_DIRECTORY/agent-data

sed "s|CONTROLLER_URL_VALUE|http://$CONTROLLER_IP:8080|" agent.service > /etc/systemd/system/agent.service
systemctl daemon-reload
systemctl enable agent
systemctl restart agent

ufw allow 22/tcp
ufw allow from $CONTROLLER_IP
ufw default deny incoming
ufw --force enable

echo "агент установлен, контроллер: $CONTROLLER_IP"
