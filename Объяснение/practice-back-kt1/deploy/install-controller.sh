#!/bin/bash
# Установка КОНТРОЛЛЕРА на Linux-машину (bare-metal / VDS / ВМ). Запуск: sudo bash install-controller.sh
# Запускается В ПАПКЕ, где лежат: controller, club, controller.json, services/, controller.service.
# На наши ВМ эту папку (/home/ubuntu/cluster-package) копирует deploy/common.ps1 → Send-Package.
# Это и есть «развернуть бизнес-приложение на любой машине без контейнеризации»:
# обычные файлы + служба systemd + firewall.

# set -e — остановить скрипт при первой ошибке (не продолжать установку «вслепую»).
set -e

# Все файлы кластера живут в /opt/cluster (стандартное место для стороннего ПО в Linux).
INSTALL_DIRECTORY=/opt/cluster

# Сначала останавливаем работающую версию: Linux не даёт перезаписать файл программы,
# пока она запущена (ошибка «Text file busy»). || true — не считать ошибкой, если службы ещё нет.
systemctl stop controller 2>/dev/null || true
# -p — создать и родительские папки, и не ругаться, если папка уже есть (повторная установка).
mkdir -p $INSTALL_DIRECTORY/artifacts $INSTALL_DIRECTORY/services
cp controller controller.json $INSTALL_DIRECTORY/
# Бинарник клуба кладём в artifacts — оттуда его скачивают агенты (GET /artifacts/club).
cp club $INSTALL_DIRECTORY/artifacts/
# Конфигурации сервисов — ТОЛЬКО на машине контроллера.
cp services/*.json $INSTALL_DIRECTORY/services/
# +x — разрешить запуск файлов (после копирования с Windows права могут потеряться).
chmod +x $INSTALL_DIRECTORY/controller $INSTALL_DIRECTORY/artifacts/club

# Регистрируем службу: systemd будет запускать контроллер при старте ОС и перезапускать при падении.
cp controller.service /etc/systemd/system/controller.service
systemctl daemon-reload      # перечитать список служб
systemctl enable controller  # включить автозапуск при загрузке
systemctl restart controller # запустить (или перезапустить, если уже работал)

# FIREWALL: «прямой доступ к сервисам извне закрыт».
ufw allow 22/tcp            # SSH — иначе потеряем управление машиной (multipass тоже ходит по SSH)
ufw allow 8080/tcp          # контроллер — единственная дверь в кластер снаружи
ufw default deny incoming   # всё остальное входящее — запрещено
ufw --force enable          # включить без вопроса «вы уверены?»
# Трафик внутри самой машины (127.0.0.1) ufw не режет — контроллер спокойно ходит к локальному агенту.

echo "контроллер установлен"
