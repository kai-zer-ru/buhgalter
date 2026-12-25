# Установка через Docker

Запуск готового образа из GHCR. Краткий обзор — в [README.md](../../README.md#docker). В образе уже есть `pg_dump` и `pg_restore`: клиент PostgreSQL на хост для контейнера ставить не нужно. Если приложение запущено бинарником, клиент нужен на машине приложения — см. [manual.md](manual.md#клиент-postgresql).

---

## Быстрый старт

```bash
cd docker
cp .env.example .env
docker pull ghcr.io/kai-zer-ru/buhgalter:latest
docker compose up -d
```

Откройте [http://localhost:8765/](http://localhost:8765/). Пока экземпляр не настроен, приложение само ведёт на `/setup`. После создания администратора, восстановления dump или импорта SQLite v1 открывается страница входа.

Тег образа: `BUHGALTER_IMAGE_TAG` в `.env` (по умолчанию `latest`).

Локальная сборка — в `docker-compose.yml` раскомментируйте `build:` и закомментируйте `image:`:

```bash
docker compose up --build -d
```

## Теги образа

| Тег      | Назначение                              |
| -------- | --------------------------------------- |
| `latest` | последний стабильный релиз              |
| `vX.Y.Z` | точная версия                           |
| `X.Y.Z`  | semver alias                            |

Платформы: **linux/amd64**, **linux/arm64** (multi-arch manifest). С v1.2.4 в CI отключены provenance attestation manifests — в GHCR снова корректно отображаются архитектуры (раньше могло показываться `unknown/unknown`).

CI (`.github/workflows/release.yml`): job `docker` параллельно с `android-apk`; `goreleaser` стартует только после обоих. Тесты на теге не гоняются повторно (`ci.yml` игнорирует `v*`). Фронт собирается на **Node 22**, Go-бинарь — нативно на runner’е с кросс-компиляцией под целевую архитектуру (`BUILDPLATFORM` / `GOOS`/`GOARCH`); слои кэшируются через GitHub Actions Cache и тег `ghcr.io/kai-zer-ru/buhgalter:buildcache`. Экшены GitHub Actions работают на Node 24. QEMU нужен только для финального `alpine`-слоя (apk). Локально: `make docker-build`.

## Данные на хосте

| На хосте (по умолчанию) | В контейнере | Назначение |
| ----------------------- | ------------ | ---------- |
| `./data`                | `/app/data`  | маркер `.configured.v2`, старый SQLite v1, **бэкапы** (`data/backups/`) |
| `./pgdata`              | `/var/lib/postgresql` | данные PostgreSQL |
| `./logs`                | `/app/logs`  | логи       |

Пути настраиваются через `BUHGALTER_HOST_DATA_DIR`, `BUHGALTER_HOST_PGDATA` и `BUHGALTER_HOST_LOGS_DIR` в `.env`. Compose поднимает сервис `postgres`, затем приложение. `POSTGRES_PASSWORD` задаёт пароль БД.

При первом `docker compose up` Docker создаёт каталоги на хосте. Entrypoint выставляет владельца **uid 1000** (`buhgalter`).

> **Бэкапы:** приложение сохраняет их в `/app/data/backups` — на хосте это `./data/backups/`. Отдельный mount `./backups` в compose зарезервирован в образе, но приложение туда не пишет.

Порт по умолчанию в compose: `127.0.0.1:8765:8765` (только localhost). Для LAN — `"8765:8765"` и `BUHGALTER_ALLOWED_HOSTS` в `.env`.

## Обновление

```bash
cd docker
docker compose pull
docker compose up -d
```

Перед обновлением сделайте бэкап (`./data/backups/` или через админку).

## Переход с named volumes

Если раньше использовались тома `buhgalter-data` / `buhgalter-backups`, а теперь bind mounts:

```bash
docker compose down
mkdir -p data logs
docker run --rm -v buhgalter-data:/from -v "$(pwd)/data:/to" alpine sh -c 'cp -a /from/. /to/'
docker compose up -d
```

Проверьте маркер `./data/.configured.v2` и что Postgres видит данные. Старый `buhgalter.db`, если он был, остаётся в `./data` для импорта на `/setup`.

## Уведомления MAX (official API)

В образе уже установлены сертификаты НУЦ Минцифры для `platform-api2.max.ru` (`docker/certs/`). Бинарник без Docker — [README](../../README.md#уведомления-max--сертификаты-минцифры).

## Reverse proxy

Для HTTPS — [nginx.md](nginx.md).
