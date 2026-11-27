#!/bin/bash
set -e

INSTALL_DIRECTORY=/opt/cluster

systemctl stop controller 2>/dev/null || true
mkdir -p $INSTALL_DIRECTORY/artifacts $INSTALL_DIRECTORY/services
cp controller controller.json $INSTALL_DIRECTORY/
cp club $INSTALL_DIRECTORY/artifacts/
cp services/*.json $INSTALL_DIRECTORY/services/
chmod +x $INSTALL_DIRECTORY/controller $INSTALL_DIRECTORY/artifacts/club

cp controller.service /etc/systemd/system/controller.service
systemctl daemon-reload
systemctl enable controller
systemctl restart controller

ufw allow 22/tcp
ufw allow 8080/tcp
ufw default deny incoming
ufw --force enable

echo "контроллер установлен"
