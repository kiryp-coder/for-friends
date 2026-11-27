# Кластер компьютерного клуба без контейнеров

Учебная практика Back, КТ 1 «Деплоймент». Язык — Go (только стандартная библиотека), без баз данных,
без Docker и Kubernetes. Сервисы ставятся на обычные Linux-машины (bare-metal / VDS) как systemd-службы.

## Из чего состоит

| Сервис | Папка | Роль |
|---|---|---|
| **Сервис-контроллер (СК)** | `cmd/controller` | прокси + балансировщик + service discovery + мониторинг + автомасштабирование, карта состояния `/status` |
| **Сервис-агент (СА)** | `cmd/agent` | стоит на каждом хосте, по команде контроллера запускает/удаляет реплики |
| **Сервис полезной нагрузки (СПП)** | `cmd/club` | API компьютерного клуба «Cyber Arena»: тарифы, компьютеры, расчёт цены |
| Генератор нагрузки | `cmd/crowd` | «толпа в пятницу вечером» — шлёт много запросов в клуб |

```
                 клиент
                   │  :8080 (единственный открытый порт)
          ┌────────▼─────────┐
          │  vm1: контроллер │── конфиги сервисов (services/*.json)
          │  + агент         │── бинарник СПП (artifacts/club)
          └──┬───────────┬───┘
     :9000   │           │  :9000        (порты агентов и реплик открыты только для контроллера)
      ┌──────▼───┐   ┌───▼──────┐
      │ vm2:агент│   │ vm3:агент│  ← vm3 вводится в работу во время демонстрации
      │ club-…   │   │ club-…   │
      └──────────┘   └──────────┘
```

## API контроллера

| Метод и путь | Что делает |
|---|---|
| `GET /status` | карта состояния кластера: сервисы, хосты, реплики (id, хост, состояние, время работы), события |
| `POST /services/{name}/scale` `{"replicas": 5}` | задать нужное количество реплик |
| `POST /hosts` `{"address": "10.0.0.5:9000"}` | вручную добавить хост |
| `POST /hosts/register` | агент сам регистрируется при старте |
| `GET /artifacts/{name}` | агент скачивает отсюда бинарник сервиса |
| `/api/{service}/...` | прокси к репликам сервиса (round-robin) |

API клуба через контроллер: `/api/club/`, `/api/club/tariffs`, `/api/club/computers?zone=vip`,
`/api/club/price?zone=vip&hours=5`.

## Развёртывание (Windows + Multipass)

Нужны Go и [Multipass](https://multipass.run) (Hyper-V).

```powershell
.\deploy\deploy.ps1              # создаёт vm1, vm2, собирает и ставит контроллер и агентов
.\demo\watch-status.ps1          # живая карта состояния кластера (в отдельном окне)
```

На любой другой Linux-машине без Multipass: собрать `GOOS=linux go build ./cmd/...`, скопировать
файлы и `deploy/*.sh`, `deploy/systemd/*.service` и выполнить
`sudo bash install-controller.sh` на машине контроллера и `sudo bash install-agent.sh <IP контроллера>` на остальных.

## Сценарии

| Сценарий | Команда |
|---|---|
| старт из состояния по умолчанию (3 реплики) | `.\deploy\deploy.ps1` |
| увеличение реплик | `.\demo\scale.ps1 -Replicas 6` |
| уменьшение реплик | `.\demo\scale.ps1 -Replicas 2` |
| остановка хоста с агентом | `multipass stop vm2` |
| остановка реплики | `multipass exec vm2 -- sudo pkill -n -f "[a]rtifacts/club"` |
| ввод нового хоста | `.\deploy\add-node.ps1 -Name vm3`, затем `.\demo\scale.ps1 -Replicas 6` |
| рост и спад нагрузки | `.\demo\crowd.ps1 -RequestsPerSecond 120 -Seconds 40` |

## Локальный запуск (без ВМ, в Linux/WSL)

```bash
go build -o bin/ ./cmd/...
mkdir -p artifacts && cp bin/club artifacts/
./bin/controller &
AGENT_PORT=9000 ./bin/agent &
curl localhost:8080/status
```
