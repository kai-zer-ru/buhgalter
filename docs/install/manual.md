# Установка вручную

Сборка бинарника и запуск на хосте без Docker.

---

## Требования

- Linux, macOS или Windows
- **PostgreSQL** на этой машине или на другом сервере в сети: пустая база и пользователь с правами на неё (см. [База и пользователь](#база-и-пользователь))
- Клиент PostgreSQL на **той же машине, где запускается бинарник**: `pg_dump` и `pg_restore` в `PATH`. Сервер БД может стоять отдельно; без клиента на машине приложения бэкапы из админки не создаются
- **Go 1.27+** и **Node.js 22+** — только если собираете из исходников (как в CI и в Docker-образе `node:22`)
- Права на запись в каталог запуска (`data/`, `logs/`)

Версия `pg_dump` должна быть не ниже версии сервера PostgreSQL.

## База и пользователь

Бинарник подключается к уже работающему PostgreSQL и сам базу не создаёт. До первого запуска подготовьте пустую базу и пользователя с правами на неё.

От суперпользователя PostgreSQL (`sudo -u postgres psql` или `psql -U postgres`):

```sql
CREATE USER buhgalter WITH PASSWORD 'смените-пароль';
CREATE DATABASE buhgalter OWNER buhgalter;
GRANT ALL PRIVILEGES ON DATABASE buhgalter TO buhgalter;
```

Если база уже есть, а пользователь создан отдельно, передайте ему права:

```sql
GRANT ALL PRIVILEGES ON DATABASE buhgalter TO buhgalter;
```

Права на схему `public` выдаются уже внутри этой базы. Подключитесь к ней (`psql -U postgres -d buhgalter`) и выполните:

```sql
GRANT ALL ON SCHEMA public TO buhgalter;
ALTER SCHEMA public OWNER TO buhgalter;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO buhgalter;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO buhgalter;
```

В `.env` укажите `BUHGALTER_DATABASE_URL`, например `postgres://buhgalter:смените-пароль@127.0.0.1:5432/buhgalter?sslmode=disable`. Миграции применяются при старте.

## Клиент PostgreSQL

Бинарник сам вызывает `pg_dump` и `pg_restore`. Пакет ставится на хост приложения, даже если `BUHGALTER_DATABASE_URL` указывает на другую машину.

Проверка:

```bash
command -v pg_dump
command -v pg_restore
pg_dump --version
```

Debian, Ubuntu, Raspberry Pi OS:

```bash
sudo apt update
sudo apt install postgresql-client
```

Fedora / RHEL:

```bash
sudo dnf install postgresql
```

macOS (Homebrew):

```bash
brew install libpq
brew link --force libpq
```

Windows: поставьте [PostgreSQL](https://www.postgresql.org/download/windows/) или отдельно Command Line Tools и добавьте каталог `bin` в `PATH`.

В Docker-образе клиент уже есть, отдельно на хост его ставить не нужно. См. [docker.md](docker.md).

## Установка

Сначала должен быть доступен PostgreSQL с пустой базой и пользователем из раздела [База и пользователь](#база-и-пользователь), и на машине приложения должен быть клиент из раздела выше. Бинарник сам БД не ставит и не запускает.

```bash
git clone https://github.com/kai-zer-ru/buhgalter.git
cd buhgalter
# в .env: BUHGALTER_DATABASE_URL=postgres://buhgalter:...@127.0.0.1:5432/buhgalter?sslmode=disable
make build
./buhgalter
```

Откройте [http://localhost:8765/](http://localhost:8765/). Пока экземпляр не настроен, приложение само ведёт на `/setup`. Создайте учётную запись администратора.

До завершения первичной настройки на `/setup` можно восстановить dump v2 (`.dump`) или импортировать SQLite v1 (`.db`). Исходный `.db` не удаляется. Restore ставится в фон: страница следит за WebSocket `/api/v2/restore/ws`. Пока задача идёт, повторно запустить восстановление нельзя, в том числе после обновления страницы. После успешного восстановления или импорта приложение открывает страницу входа.

### Raspberry Pi / linux arm64 (aarch64)

На x86/amd64-хосте можно кросс-собрать бинарник для Pi 3/4/5 и других ARM64:

```bash
make build-arm
# → bin/buhgalter-linux-arm64
```

Скопируйте файл на устройство и запускайте там. CGO не требуется. На устройстве нужен доступный PostgreSQL с пустой базой и пользователем, `BUHGALTER_DATABASE_URL` и клиент `postgresql-client` (`pg_dump` / `pg_restore`), даже если база на другом сервере.

## Каталоги данных

| Путь            | Назначение                          |
| --------------- | ----------------------------------- |
| `data/`         | `.configured.v2`, старый SQLite v1 при импорте |
| `data/backups/` | dump PostgreSQL (`*.dump`)          |
| `logs/`         | логи                                |

## Обновление

```bash
git pull
make build
# остановите старый процесс, запустите ./buhgalter снова
```

Перед обновлением сделайте бэкап в **Настройки → Админка → Бэкапы** или `pg_dump`. Кнопка «Запустить сейчас» ставит dump в фон: интерфейс ждёт `GET /api/v2/admin/backups/jobs/{id}`, пока задача не станет `done` или `failed`. После перезагрузки страница спрашивает `GET /api/v2/admin/backups/jobs/current` и, если dump ещё идёт, снова показывает, что бэкап создаётся. Восстановление из файла тоже фоновое: `POST /api/v2/admin/backups/restore` возвращает задачу, веб и Android следят за WebSocket `/api/v2/restore/ws`. Пока restore идёт, форма восстановления недоступна; после обновления страницы клиент снова подхватывает текущую задачу.

## Переменные окружения

Создайте `.env` в каталоге запуска (шаблон для Docker: [docker/.env.example](../../docker/.env.example) — пути внутри контейнера замените на локальные).

Основные переменные: `BUHGALTER_DATABASE_URL`, `BUHGALTER_ADDR`, `BUHGALTER_DATA_DIR`, `BUHGALTER_LOG_DIR`, `BUHGALTER_ALLOWED_HOSTS`.

Полный список и примеры — в [README.md](../../README.md#переменные-окружения).

`BUHGALTER_STATIC_EMBED=false` нужен только при разработке с отдельным Vite (`make dev-server` + `make dev-web`).

## Разработка

См. раздел [Разработка](../../README.md#разработка) в корневом README.
