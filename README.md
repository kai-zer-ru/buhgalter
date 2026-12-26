<p align="center">
  <img src=".images/logo.png" alt="Бухгалтер" width="480">
</p>

# Бухгалтер

Self-hosted учёт финансов: один бинарник с веб-интерфейсом и API, PostgreSQL рядом, плюс отдельное Android-приложение к вашему серверу. Данные остаются у вас — на своей машине или VPS.

**Стек:** Go (API), PostgreSQL, SvelteKit (веб и Android UI).

[![GitHub](https://img.shields.io/badge/GitHub-kai--zer--ru%2Fbuhgalter-blue?logo=github)](https://github.com/kai-zer-ru/buhgalter)
[![Т-Банк](https://img.shields.io/badge/донат-Т--Банк-FFDD2D.svg)](https://www.tbank.ru/rm/r_wKLcbFgjYa.ncgWMwrHSA/vyQvd5941/)
[![Сбербанк](https://img.shields.io/badge/донат-Сбербанк-21A038.svg)](https://messenger.sbrf.ru/sl/fFaIF59ATtVRF1bfa)
[![Альфа-Банк](https://img.shields.io/badge/донат-Альфа--Банк-EF3124.svg)](https://web.alfabank.ru/public/mrv2/xJAmm7MFwl)

---

## Сообщество и поддержка

Новости, обновления и помощь:

- **Telegram** — [@kai_zer_ru_ha](https://t.me/kai_zer_ru_ha)
- **Max** — [kai_zer_ru_ha](https://max.ru/channel_kai_zer_ru_ha)
- **Дзен** — [kai_zer_ru_ha](https://dzen.ru/kai_zer_ru_ha)
- **VK** — [kai_zer_ru_ha](https://vk.com/kai_zer_ru_ha)
- **Обсуждение** — [чат в Max](https://max.ru/join/KoCsTSA3VGOCiIFdSAW0myVJEwXZi-rt9fTfGxdgk6A)
- **Поддержка автора** - [Мой сайт](https://kai-zer.ru/support)

---

## Содержание

- [О проекте](#о-проекте)
- [Демо](#демо)
- [Android-клиент](#android-клиент)
- [Банковские push: «Конфиденциальные данные скрыты» (Android 15+)](#банковские-push-конфиденциальные-данные-скрыты-android-15)
- [Установка](#установка)
- [Nginx (reverse proxy + HTTPS)](#nginx-reverse-proxy--https)
- [Первый запуск (/setup)](#первый-запуск-setup)
- [Переменные окружения](#переменные-окружения)
- [Сканер чеков: токен proverkacheka](#сканер-чеков-токен-proverkacheka)
- [Уведомления MAX — сертификаты Минцифры](#уведомления-max--сертификаты-минцифры)
- [Бэкапы](#бэкапы)
- [Обновление](#обновление)
- [Отладочные логи](#отладочные-логи)
- [Документация](#документация)
- [API-документация](#api-документация)
- [Разработка](#разработка)
- [Лицензия](#лицензия)

## О проекте

Бухгалтер помогает вести счета, операции, долги и кредиты, смотреть статистику и бюджет, получать уведомления в Telegram или MAX. Подходит для одного пользователя, семьи или небольшой команды на собственном хостинге: у каждого личный учёт, общие счета видны всей группе.

**Основные возможности:**

- **Счета и операции** — наличные, банковские и кредитные карты; группы «Мои средства» и «Кредитные средства»; архивация и мягкое удаление с переводом остатка; автопополнение банковского счёта по порогу (перевод сразу после триггерной операции, в ленте выше неё). Категории и подкатегории с иконками (создание и правка). Доходы, расходы и переводы — в поле суммы можно складывать и вычитать (`7899+500`). Комиссия при переводе или списании с кредитки привязана к операции и отдельно не редактируется. Плановые операции, повтор из меню строки, периодические списания, **шаблоны** для частых ручных платежей. На операции — **магазин** (основное имя, алиасы, объединение дублей) и **теги**; в выпадающих списках счета в том же порядке, что на главной.
- **Семья / команда** — группа на одном сервере: приглашение кодом, ссылкой или QR, владелец и участники, передача владения, выход и роспуск. Личные счета остаются личными, семейные видны всем; справочники «Личные / Семья», фильтр «Всё / Личное / Семья» на главной, в статистике и бюджете. Модуль можно выключить в админке. Подробнее — [docs/household.md](docs/household.md).
- **Валюта счёта** — у каждого счёта своя валюта (RUB, USD, EUR, CNY, KZT, BYN, TRY, GBP); итоги главной по валютам без смешения, перевод между валютами — обмен с двумя суммами; статистика и бюджет — по выбранной валюте.
- **Кредитные карты** — лимит, погашение переводом (можно сверх лимита — остаток остаётся на карте), списание комиссии; смена лимита — отдельным действием «Изменить лимит» (не в форме редактирования счёта).
- **Долги** — дать или взять в долг; при погашении можно учитывать или не учитывать движение по счёту.
- **Кредиты** — потребительские и ипотека: график платежей, опциональный учёт суммы займа в балансе, правка будущих сумм, оплата вручную и автосписание по расписанию. Расход из формы (категория «Кредиты» → список кредитов) или **«Сделать платежом по кредиту»** из журнала привязывается к ближайшему платежу графика.
- **Подписки** — отдельный экран для сервисов: сводка «в месяц», три ближайшие даты списания (можно править), привязка истории; учитываются в плановом остатке вместе с периодическими. Раннее списание банка, привязанное к подписке, закрывает ближайший слот очереди — без «лишнего» автосписания на завтра. Уже привязанная операция в меню строки больше не предлагает повторную привязку.
- **Бюджет** — помесячные лимиты по категориям, план vs факт, подсказка «уже потрачено» при создании лимита, уведомления при пересечении порога.
- **Статистика** — сводка, разбивка по периодам и категориям (подкатегории под спойлером, колонки бюджета), поиск по операциям; **нетто-капитал** (активы − обязательства) и ряд по месяцам; на вебе — графики Chart.js, на Android — карточка и список без графиков.
- **Правила категорий и «Разобрать»** — категория → счёт по умолчанию в форме; текст описания → категория; очередь операций без категории с возможностью сохранить правило «всегда так».
- **Импорт и экспорт** — Cubux (только операции, явный `format=cubux`) и нативный CSV «Бухгалтер» для полного переноса учёта между серверами (счета, справочники с алиасами магазинов, операции, кредиты, долги, подписки и остальное). Без `format` выгрузка — «Бухгалтер». Прогресс импорта на вебе — по WebSocket (с poll как запасным вариантом). В профиле — **«Удалить данные»**: сброс учёта без удаления логина.
- **Уведомления** — Telegram и MAX: напоминания о долгах, кредитах, плановых операциях, подписках и бюджете; предупреждение о нехватке средств; ссылки на разделы и исходящие кнопки. Кнопки по умолчанию стоят в каждом шаблоне: их можно переставить, удалить из шаблона нельзя. Каналы и шаблоны настраиваются в вебе. Для official API MAX нужны [сертификаты Минцифры](#уведомления-max--сертификаты-минцифры).
- **Админка** — пользователи (модерация регистрации, блокировка), сброс пароля, бэкапы, диагностика, внешний URL для reverse proxy, **включение/отключение модулей** (долги, кредиты, бюджет, подписки и др.).
- **Android-клиент** — приложение к вашему инстансу: вход по логину/паролю или API-токену, офлайн-очередь, синхронизация операций с сервером (в т.ч. правок из веба), виджеты, share-intent, поиск сервера в LAN (mDNS), PIN и биометрия, **перехват push и SMS банков и платёжных приложений** → черновик операции или перевод (в т.ч. Принять/Отклонить в шторке; SMS из MessagingStyle). APK — в [GitHub Releases](https://github.com/kai-zer-ru/buhgalter/releases). Подробнее — [Android-клиент](#android-клиент) и [docs/android-client.md](docs/android-client.md).
- **Интерфейс** — светлая / тёмная / «Как на устройстве»; веб и Android со stale-while-revalidate кешем справочников. На **вебе** — живые обновления по WebSocket (другая вкладка / телефон / автосписание без F5; точечный invalidate затронутых блоков); без сокета — SWR с cooldown. На главной веба — подсказка, если нет ближайших подписок и периодических.

Детали интерфейса, API и модели данных — в [документации](docs/README.md).

## Демо

Попробовать без установки: **[buhgalter-demo.kai-zer.ru](https://buhgalter-demo.kai-zer.ru/)**

| Логин | Пароль      |
| ----- | ----------- |
| demo  | demo_1_demo |

Android открывает этот стенд кнопкой «Войти в демо-режим».

На демо-стенде в админке задан **внешний URL** (тот же домен). При подключении Android-приложения по LAN домен из настроек показывается в списке найденных серверов рядом с локальным адресом.

**Сканер чеков на демо-стенде не работает.** Состав чека запрашивается у [proverkacheka.com](https://proverkacheka.com/), а лимита запросов провайдера не хватает на общий стенд. На своём сервере модуль включается своим токеном — см. [Сканер чеков](#сканер-чеков-токен-proverkacheka).

## Android-клиент

Мобильное приложение к вашему self-hosted инстансу. Исходники — каталог `android/` (UI в `android/ui/`; веб `web/` в APK не входит). Требуется **Android 8.0+**.

**Распространение:** APK из [GitHub Releases](https://github.com/kai-zer-ru/buhgalter/releases) (universal и per-ABI). Google Play не планируется.

**Первый запуск:**

1. **Адрес сервера** — поиск в Wi‑Fi (mDNS `_buhgalter._tcp` + скан подсети на порту API) или ручной ввод **LAN URL**; проверка `GET /api/v2/health`.
2. **Вход** — логин и пароль **или** API-токен из веб-интерфейса (Настройки → API-токены).

Позже в **Настройки → Сервер**: внешний URL (для мобильной сети), до 5 домашних Wi‑Fi (SSID), fallback LAN→внешний, доверие к self-signed HTTPS, отладочные логи.

**Основное:**

- Счета, операции, переводы, долги, кредиты (пошаговое создание), подписки, бюджет, статистика (в т.ч. нетто-капитал), правила категорий и «Разобрать», шаблоны, магазины/теги (поиск по алиасам), импорт/экспорт, настройки (перехват банка есть; каналы Telegram/MAX — в вебе), админка (без управления пользователями и без переключателей модулей — модули только в web).
- Офлайн: очередь изменений (операции, переводы, категории, долги в т.ч. погашение, счета, бюджет, действия по кредитам без создания, периодические, подписки) с replay при появлении сети; справочники (категории, магазины, теги и др.) и карточки разделов (счета, должники, кредиты) хранятся на устройстве и не стираются при записи. После сохранения операции блок «Последние операции» на главной остаётся из снимка на устройстве — не пустеет и не зависает на «Загрузка…», если сеть пропала.
- Синхронизация: ручной pull подтягивает с сервера добавление, правку и удаление операций (в т.ч. сделанные в вебе и не на первой странице списка) и обновляет кеш списков и карточек.
- **Перехват push и SMS банков и платёжных приложений** (opt-in): черновики расхода/дохода из уведомлений или SMS → подтверждение в форме; в шторке — **Принять** / **Отклонить**; из истории — снова создать операцию или перевод без ручного ввода суммы. Сумма в тексте считается операцией, если рядом валюта: ₽, руб, `RUB` или `RUR` (Альфа). SMS из приложения «Сообщения» (MessagingStyle) тоже попадают в историю. Кошельки (MIR Pay, Samsung Pay, СБПэй и др.) — тот же пайплайн; «перевод по …» → расход, «перевод от …» → доход, пара с одной суммой → перевод между своими счетами. Маркетинг и доставка приложений маркетплейсов (WB / Ozon) не создают черновик и не засоряют шторку. Один банк можно привязать к нескольким счетам; привязки банк/карта→счёт хранятся на сервере и переживают переустановку APK.
- Ввод суммы — своя цифровая клавиатура с `+` / `−`.
- Виджеты: быстрые действия, «Мои средства», бюджет, «Скоро» (кредит / долг / плановые / подписки / периодические), один счёт. Суммы скрыты, пока нужен PIN, если не включена опция «показывать виджеты при блокировке».
- «Поделиться» из других приложений открывает форму расхода; ярлыки лаунчера — расход / доход / перевод.
- Блокировка PIN + биометрия (кнопка отпечатка на клавиатуре PIN); при выходе, отключении сервера или истечении сессии блокировка сбрасывается. Штатный клон ОС (Dual Apps) не поддерживается — не запускается и не ломает основную копию. После удаления APK сессия не восстанавливается из бэкапа системы.
- Тема: светлая / тёмная / «Как на устройстве»; status bar следует теме; тематическая иконка лаунчера (Material You).
- При сбое загрузки экрана — сообщение и «Повторить».
- Если APK отстаёт от сервера — при необходимости подтягиваются строки интерфейса (`GET /api/v2/ui/i18n/{lang}`).

**Сборка:** нужны **Node.js 22+**, JDK 21 и Android SDK. Команды: `make android-sync`, `make android-apk`, `make android-install`. Документация: [docs/android-client.md](docs/android-client.md), [android/README.md](android/README.md).

Сервер для discovery публикует mDNS (`BUHGALTER_MDNS_ENABLED`, по умолчанию `true`). Для доступа по LAN-IP добавьте хост в `BUHGALTER_ALLOWED_HOSTS` или настройте внешний URL в админке.

## Банковские push: «Конфиденциальные данные скрыты» (Android 15+)

На **Android 15 и новее** система может отдавать приложению-слушателю вместо текста банковского push заглушку **«Конфиденциальные данные скрыты.»** В истории Бухгалтера тогда: банк в allowlist, но **«не распознано как операция»** — парсеру не видна сумма. Доступ «Бухгалтер — уведомления банков» при этом уже выдан: его недостаточно.

Это разметка **Android System Intelligence** (часто через пункт **«Улучшенные уведомления»** / Enhanced notifications): эвристика ищет «похожие на код» фрагменты и по ошибке режет обычные покупки (сумма, маска карты `*1234`). На разных телефонах и прошивках поведение разное при одних и тех же «стандартных» настройках.

### Без компьютера: выключить «Улучшенные уведомления»

1. Откройте **Настройки** телефона.
2. В **поиске** настроек введите: **`Улучшенные уведомления`** (или `Enhanced`, `умные уведомления`, `предложения в уведомлениях`).
3. Найденный пункт — **выключите**.

Если поиска нет — вручную: **Настройки → Уведомления** (или **Уведомления и строка состояния**) → блок **Общие** / **Ещё** / **Другие настройки уведомлений** → **Улучшенные уведомления** → выкл.

Не путать с «скрывать содержимое на экране блокировки» и с доступом слушателя в Бухгалтере.

**Проверка:** новая покупка → **Банковские уведомления → История**. В теле должны быть сумма и магазин, не заглушка. Старые записи с заглушкой сами не обновятся.

**Минус:** могут пропасть умные ответы и подсказки действий в шторке мессенджеров.

На части Honor / MagicOS пункта нет — тогда только вариант с ADB ниже.

### С компьютером (ADB)

Разрешить Бухгалтеру читать sensitive-уведомления (Enhanced можно оставить включённым):

1. Включите **параметры разработчика** и **отладку по USB**.
2. Подключите телефон к ПК с [platform-tools](https://developer.android.com/tools/releases/platform-tools).
3. Выполните:

```bash
adb shell cmd appops set --user 0 ru.kai_zer.buhgalter RECEIVE_SENSITIVE_NOTIFICATIONS allow
```

4. Перезагрузите телефон и проверьте **новую** покупку в истории.

Подробнее о перехвате — [docs/android-client.md](docs/android-client.md), [roadmap/notification-intercept.md](roadmap/notification-intercept.md), [roadmap/notification-intercept-harden.md](roadmap/notification-intercept-harden.md).

## Установка

Образ Docker: `ghcr.io/kai-zer-ru/buhgalter` (тег `latest`). Порт приложения — **8765**.

После любого способа ниже откройте [http://localhost:8765/setup](http://localhost:8765/setup) и пройдите [первый запуск](#первый-запуск-setup).

**Каталоги по умолчанию:**

| Каталог         | Содержимое                             |
| --------------- | -------------------------------------- |
| `data/`         | маркер установки `.configured.v2`, старый SQLite v1 при импорте |
| `data/backups/` | dump PostgreSQL (`*.dump`)             |
| `logs/`         | логи приложения                        |

Настройки (порт, allowed hosts) — через `.env`, см. [переменные окружения](#переменные-окружения). Подробнее: [docs/install/docker.md](docs/install/docker.md), [docs/install/manual.md](docs/install/manual.md).

Если запускаете бинарник (не Docker), заранее подготовьте PostgreSQL: [пустая база и пользователь с правами](#postgresql-для-бинарника-и-сборки-из-исходников). На этой же машине нужен клиент PostgreSQL: `pg_dump` и `pg_restore`. База может быть на другом сервере. Установка клиента — в [docs/install/manual.md](docs/install/manual.md#клиент-postgresql). В Docker-образе клиент уже есть.

Пока **внешний URL** в админке не задан, доступны Host из `BUHGALTER_ALLOWED_HOSTS` и **localhost** / loopback Host — только с loopback-клиента (`127.0.0.1` / `::1`).

### docker run

Один контейнер приложения без Postgres не стартует. Для быстрой проверки поднимите Postgres и приложение в одной сети:

```bash
docker pull postgres:19
docker pull ghcr.io/kai-zer-ru/buhgalter:latest

docker network create buhgalter
docker run -d --name buhgalter-pg --network buhgalter \
  -e POSTGRES_USER=buhgalter \
  -e POSTGRES_PASSWORD=buhgalter \
  -e POSTGRES_DB=buhgalter \
  -v buhgalter-pgdata:/var/lib/postgresql \
  postgres:19

docker run -d --name buhgalter --network buhgalter \
  -p 8765:8765 \
  -v buhgalter-data:/app/data \
  -v buhgalter-logs:/app/logs \
  -e BUHGALTER_DATABASE_URL=postgres://buhgalter:buhgalter@buhgalter-pg:5432/buhgalter?sslmode=disable \
  --env-file .env \
  --restart unless-stopped \
  ghcr.io/kai-zer-ru/buhgalter:latest
```

`-p 8765:8765` — доступ с любого интерфейса хоста. Только с этой машины: `-p 127.0.0.1:8765:8765`.

Локальная сборка образа: `make docker-build` (тег `buhgalter:local`), подставьте имя образа в `docker run`.

### docker compose

Рекомендуемый способ для постоянной установки — [docker/docker-compose.yml](docker/docker-compose.yml):

```bash
cd docker
cp .env.example .env
docker pull ghcr.io/kai-zer-ru/buhgalter:latest
docker compose up -d
```

Данные на хосте: `./data`, `./logs`; бэкапы — в `./data/backups/`.

Порт в compose по умолчанию: `127.0.0.1:8765:8765`. Для доступа с других устройств в LAN замените на `"8765:8765"` и добавьте IP в `BUHGALTER_ALLOWED_HOSTS`.

Локальная сборка — в `docker-compose.yml` раскомментируйте `build:` и закомментируйте `image:`:

```yaml
build:
  context: ..
  dockerfile: docker/Dockerfile
```

```bash
docker compose up --build -d
```

### PostgreSQL для бинарника и сборки из исходников

Готовый бинарник и сборка из исходников подключаются к уже работающему PostgreSQL. Сервер может стоять на этой машине или на другом хосте в сети. Приложение само базу не создаёт: до первого запуска нужны пустая база и пользователь с правами на неё.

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

В `.env` укажите `BUHGALTER_DATABASE_URL`, например `postgres://buhgalter:смените-пароль@127.0.0.1:5432/buhgalter?sslmode=disable`. Миграции применяются при старте. На машине приложения нужен клиент `pg_dump` / `pg_restore` — см. [установку клиента](docs/install/manual.md#клиент-postgresql).

### Бинарник с GitHub Releases

Сначала подготовьте [PostgreSQL](#postgresql-для-бинарника-и-сборки-из-исходников): работающий сервер, пустая база и пользователь с правами на эту базу.

На странице [Releases](https://github.com/kai-zer-ru/buhgalter/releases) скачайте архив под свою ОС и файл `checksums.txt`. Посчитайте SHA-256 скачанного архива и сравните с строкой для этого файла в `checksums.txt`. Суммы должны совпасть. В командах ниже подставьте имя своего архива.

Linux:

```bash
sha256sum имя-архива.tar.gz
```

macOS:

```bash
shasum -a 256 имя-архива.tar.gz
```

Windows (PowerShell):

```powershell
Get-FileHash .\имя-архива.zip -Algorithm SHA256
```

`Get-FileHash` печатает хеш заглавными буквами, в `checksums.txt` он строчными — сравнивайте без учёта регистра.

После проверки распакуйте архив и запустите. Linux и macOS:

```bash
tar -xzf имя-архива.tar.gz
./buhgalter
```

Windows: распакуйте zip и запустите `buhgalter.exe`.

Запускайте из каталога, где создадутся `data/` и `logs/`, или укажите пути в `.env`. Нужны доступный PostgreSQL, пустая база с пользователем и клиент `pg_dump` / `pg_restore` на этой машине.

### Сборка из исходников

Нужны **Go 1.27+**, **Node.js 22+** (сборка фронтенда), `make` и [PostgreSQL](#postgresql-для-бинарника-и-сборки-из-исходников): работающий сервер, пустая база и пользователь с правами на эту базу.

```bash
git clone https://github.com/kai-zer-ru/buhgalter.git
cd buhgalter
make build
./buhgalter
```

Бинарник также попадает в `bin/buhgalter`. Для Raspberry Pi / linux arm64: `make build-arm` → `bin/buhgalter-linux-arm64`. Подробнее — [docs/install/manual.md](docs/install/manual.md).

Если `make build` падает с `EACCES` на `web/build` — `make fix-build-perms`.

## Nginx (reverse proxy + HTTPS)

Приложение слушает HTTP на `:8765` без встроенного TLS. Для HTTPS поставьте nginx (или другой reverse proxy) перед бинарником или контейнером.

Готовый пример: [docker/nginx.conf.example](docker/nginx.conf.example).

```nginx
server {
    server_name buhgalter.my-site.ru;

    location /api/v2/realtime {
        proxy_pass http://127.0.0.1:8765;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 3600s;
    }

    location /api/v2/restore/ws {
        proxy_pass http://127.0.0.1:8765;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 3600s;
    }

    location / {
        proxy_pass http://127.0.0.1:8765;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    listen 443 ssl;
    ssl_certificate /etc/ssl/fullchain.pem;
    ssl_certificate_key /etc/ssl/privkey.pem;
}
```

`Host $host` обязателен: доступ сверяется по заголовку `Host`, не по `X-Forwarded-Host` (иначе **403**).

Блоки `/api/v2/realtime` и `/api/v2/restore/ws` нужны для WebSocket: живые обновления веба и прогресс восстановления БД. Без `Upgrade` на `/realtime` клиент тихо откатывается на SWR — учёт продолжит работать.

В **Настройки → Админка** укажите **внешний URL** — например `https://buhgalter.my-site.ru` — для ссылок в уведомлениях и доступа из интернета.

Подробнее: [docs/install/nginx.md](docs/install/nginx.md).

## Первый запуск (/setup)

При первом запуске откроется `/setup`:

1. Имя и логин администратора
2. Пароль (дважды): минимум 8 символов, хотя бы одна буква и одна цифра, не совпадает с логином
3. При необходимости — restore dump PostgreSQL (`.dump`) или импорт SQLite v1 (`.db`) до завершения настройки. Исходный `.db` остаётся на диске.

Факт завершения установки v2 хранится в `data/.configured.v2`. Маркер v1 `data/.configured` на setup не влияет. Восстановление бэкапа **не** сбрасывает маркер v2.

Если приложение за reverse proxy — см. [Nginx](#nginx-reverse-proxy--https) и поле **внешний URL** в админке.

## Переменные окружения

Файл `.env` читается при старте (путь — `BUHGALTER_ENV_FILE`, по умолчанию `.env` в **текущем рабочем каталоге**). Приложение **не изменяет** `.env`. Уже заданные в shell переменные не перезаписываются.

**Где разместить `.env`:**

- **Бинарник** — рядом с `./buhgalter` (каталог запуска). Или укажите путь через `BUHGALTER_ENV_FILE`.
- **Docker Compose** — `cp docker/.env.example docker/.env` и отредактируйте.

**Пример для доступа по IP/домену без reverse proxy:**

```env
BUHGALTER_ALLOWED_HOSTS=["192.168.1.100","example.com"]
```

| Переменная                | По умолчанию                      | Описание |
| ------------------------- | --------------------------------- | -------- |
| `BUHGALTER_ADDR`          | `:8765`                           | Адрес и порт HTTP-сервера |
| `BUHGALTER_DATABASE_URL`  | —                                 | URL PostgreSQL, обязателен. Пример: `postgres://buhgalter:buhgalter@127.0.0.1:5432/buhgalter?sslmode=disable` |
| `BUHGALTER_DB_PATH`       | `./data/buhgalter.db`             | Подсказка, где искать SQLite v1 для импорта; рабочую БД не открывает |
| `BUHGALTER_DATA_DIR`      | `./data`                          | Каталог данных (`.configured.v2`, `backups/`, старый `.db`) |
| `BUHGALTER_LOG_DIR`       | `./logs`                          | Каталог логов |
| `BUHGALTER_LOG_MODE`      | `prod`                            | `prod` — редактирование чувствительных заголовков; `dev` — полные request-логи |
| `BUHGALTER_CORS_ORIGINS`  | `*`                               | CORS: `*` отражает Origin запроса (нужно для cookie-сессий) |
| `BUHGALTER_ENV_FILE`      | `.env`                            | Путь к файлу `.env` |
| `BUHGALTER_ALLOWED_HOSTS` | `[]` | Host для прямого доступа (JSON-массив). Host localhost/loopback без записи в списке — только с loopback-клиента. Не добавляйте localhost в список: это снова пустит поддельный Host с удалённого IP |
| `BUHGALTER_STATIC_EMBED`  | `true`                            | Встроенный фронтенд (`false` — отдельный Vite dev) |
| `BUHGALTER_MDNS_ENABLED`  | `true`                            | Публикация `_buhgalter._tcp` в LAN для Android discovery |
| `BUHGALTER_MDNS_NAME`     | `Buhgalter`                       | Имя экземпляра в mDNS |

Миграции БД применяются автоматически при старте (goose).

## Сканер чеков: токен proverkacheka

Импорт расходов из чека и прикрепление чека к уже созданной операции. Состав позиций берётся у [proverkacheka.com](https://proverkacheka.com/). Токен задаёт **администратор инстанса** (не в `.env`): один на весь сервер, вместе с feature flag `receipt_scanner`. Без токена сканер не работает.

QR кассового чека читается **на устройстве** (камера или файл, веб и Android). На сервер уходит строка QR, не снимок. Сервер по ней запрашивает чек у proverkacheka и показывает позиции для подтверждения. Сохранение создаёт **одну** операцию на итог чека и прикрепляет к ней чек. Прикрепление к уже созданной операции новых операций не создаёт.

### Как получить токен

1. Зарегистрируйтесь и войдите на [proverkacheka.com](https://proverkacheka.com/).
2. Откройте профиль / настройки API (на сайте — **«Токен доступа к API»** или аналог).
3. Скопируйте токен. Не публикуйте его в git, issue и чатах.

Проверка вручную (подставьте свой токен и строку QR с чека):

```bash
curl -sS -X POST 'https://proverkacheka.com/api/v1/check/get' \
  -H 'Content-Type: application/json' \
  -d '{"token":"ВАШ_ТОКЕН","qrraw":"t=20260706T1753&s=4047.50&fn=7384440900988131&i=6614&fp=0538715847&n=1"}'
```

В ответе должны быть позиции товаров, не только итог.

### Куда ввести в buhgalter

**Админка** → настройки → **API чеков** (write-only: значение не показывается, только флаг «настроено»). Перезапуск после сохранения не нужен.

### Ограничения платформы

Только QR чеков **54-ФЗ** (кассовые чеки РФ). Код читается в приложении; фото на сервер не отправляется и не хранится. Сколько чеков можно запросить, задаёт тариф proverkacheka, не buhgalter. На [демо-стенде](#демо) сканер из‑за этого лимита не работает. ИИ по фото и вложение снимка к операции не поддерживаются.

Подробнее о потоках UI и API — [docs/receipt-scanner.md](docs/receipt-scanner.md). Для разработчиков — [docs/receipt-scanner-proverkacheka.md](docs/receipt-scanner-proverkacheka.md).

## Уведомления MAX — сертификаты Минцифры

Официальный API MAX (`platform-api2.max.ru`) использует TLS-сертификаты **НУЦ Минцифры**. Без доверия к ним отправка через провайдер **official** завершится ошибкой TLS.

**Важно:** нужен **Sub CA 2024** (`russian_trusted_sub_ca_2024_pem.crt`), а не старый выпуск 2022 года.

Для **нативного бинарника** (не Docker) — **два шага**: сначала скачать PEM, затем **обязательно** установить их в доверенные CA **ОС** (раздел «Linux» ниже). Одного распаковывания в `~/certs` **недостаточно**: бинарник смотрит системное хранилище, перезапуск приложения без `update-ca-certificates` / `update-ca-trust` TLS не починит.

**Шаг 1 — скачать** (Linux):

```bash
mkdir -p ~/certs && cd ~/certs
curl -fsSLO https://gu-st.ru/content/lending/linux_russian_trusted_root_ca_pem.zip
curl -fsSLO https://gu-st.ru/content/lending/russian_trusted_sub_ca_pem.zip
unzip -o linux_russian_trusted_root_ca_pem.zip
unzip -o russian_trusted_sub_ca_pem.zip
```

**Шаг 2 — установить в систему** — см. «Linux» ниже (для Raspberry Pi OS / Debian — блок Debian, Ubuntu).

Портал для всех ОС: **[gosuslugi.ru/crt](https://www.gosuslugi.ru/crt)**.

### Образ GHCR

В образе `ghcr.io/kai-zer-ru/buhgalter` сертификаты уже добавлены. **Дополнительных действий не требуется.**

### Linux (шаг 2)

**Debian, Ubuntu:**

```bash
cd ~/certs
sudo cp russian_trusted_root_ca_pem.crt russian_trusted_sub_ca_2024_pem.crt /usr/local/share/ca-certificates/
sudo update-ca-certificates
```

**Fedora, RHEL, AlmaLinux, Rocky:**

```bash
cd ~/certs
sudo cp russian_trusted_root_ca_pem.crt russian_trusted_sub_ca_2024_pem.crt /etc/pki/ca-trust/source/anchors/
sudo update-ca-trust
```

**Arch Linux:**

```bash
cd ~/certs
sudo cp russian_trusted_root_ca_pem.crt /etc/ca-certificates/trust-source/anchors/russian_trusted_root_ca.crt
sudo cp russian_trusted_sub_ca_2024_pem.crt /etc/ca-certificates/trust-source/anchors/russian_trusted_sub_ca_2024.crt
sudo update-ca-trust
```

После установки перезапустите процесс `buhgalter` (systemd, docker compose и т.п.) и проверьте TLS.

Проверка (успех — любой HTTP-код **без** `curl: (60) SSL certificate...`):

```bash
curl -v https://platform-api2.max.ru/
```

### Windows

1. Скачайте сертификаты с [gosuslugi.ru/crt](https://www.gosuslugi.ru/crt).
2. Установите Root CA и Sub CA 2024 в **Доверенные корневые центры сертификации** (локальный компьютер).
3. Перезапустите `buhgalter.exe`.

### macOS

Импортируйте оба сертификата в **Системную** связку ключей → **Доверие** → **Всегда доверять**. Перезапустите бинарник.

### Секретный ключ уведомлений

Токены Telegram и MAX шифруются AES-256-GCM. Ключ задаётся в **Настройки → Админка** — ровно **32 символа**.

## Бэкапы

В интерфейсе: **Настройки → Админка → Бэкапы**.

- Ручное создание в фоне (сразу ответ, dump отдельно) и скачивание копии базы
- Автобэкап по расписанию
- Восстановление из dump PostgreSQL `.dump` / `.sql` (подтверждение `RESTORE`)

Файлы лежат в `{каталог данных}/backups/` — при локальном запуске это `data/backups/`, в Docker — `./data/backups/` на хосте.

## Обновление

Сделайте бэкап, замените бинарник или образ, перезапустите. Миграции применятся при старте. Что изменилось — в [CHANGELOG.md](CHANGELOG.md).

Если стоите за nginx — добавьте `location /api/v2/realtime` и `location /api/v2/restore/ws` с `Upgrade` (см. [Nginx](#nginx-reverse-proxy--https)). Без `Upgrade` на `/realtime` веб останется на SWR.

**Docker:**

```bash
cd docker
docker compose pull
docker compose up -d
```

**Android:** новый APK из [Releases](https://github.com/kai-zer-ru/buhgalter/releases) или из попапа «Версии» в боковом меню приложения.
## Отладочные логи

### Сервер (Go)

Каталог логов — `BUHGALTER_LOG_DIR` (по умолчанию `./logs`). Режим — `BUHGALTER_LOG_MODE`:

| Режим | Поведение |
| ----- | --------- |
| `prod` (по умолчанию) | Безопасные request-логи: чувствительные заголовки (`Authorization`, cookie и т.п.) редактируются |
| `dev` | Полные request-логи и расширенная диагностика при ошибках API |

Ответ API при внутренней ошибке по-прежнему общий (`INTERNAL_ERROR`). В `logs/app.log` у запроса со статусом 5xx есть поле `err` с причиной: нет `pg_dump`, отказ PostgreSQL, сбой restore и т.п. Пароль из `BUHGALTER_DATABASE_URL` в эту строку не попадает. Ищите `"status":500` или `"level":"ERROR"`.

Для отладки доступа с телефона или reverse proxy временно можно поставить `BUHGALTER_LOG_MODE=dev` в `.env` и перезапустить сервер. Audit-лог действий пользователей — отдельно в `logs/audit/`.

### Android-клиент

**Настройки → Сервер → «Включить логирование».** Пока переключатель включён, в `localStorage` накапливается журнал (до 3000 событий):

- HTTP-запросы к API (метод, путь, статус, время; **токены и пароли не пишутся**)
- Синхронизация outbox и прогрев ref-cache
- SWR-кеш (hit / revalidate / offline miss)
- Смена доступности сервера
- Навигация и bootstrap
- Необработанные ошибки и `unhandledrejection`

При **выключении** логирования — диалог: сохранить файл `buhgalter-debug-*.log` в папку **Загрузки** на устройстве или пропустить. В начале файла — снимок окружения (версия приложения, URL сервера, профиль, outbox, reachability).

Для воспроизведения багов: включить логирование → повторить сценарий → выключить и сохранить файл.

Подробнее: [docs/android-client-platform.md](docs/android-client-platform.md#отладочное-логирование).

## Документация

Справочники по установке, данным, UI и API — [docs/README.md](docs/README.md). История изменений — [CHANGELOG.md](CHANGELOG.md).

## API-документация

OpenAPI доступна без авторизации:

- **Демо:** [buhgalter-demo.kai-zer.ru/docs](https://buhgalter-demo.kai-zer.ru/docs)
- **После запуска:** [http://localhost:8765/docs](http://localhost:8765/docs)
- **Исходник:** [docs/api/openapi.yaml](docs/api/openapi.yaml)

В режиме разработки (`make dev-server` + `make dev-web`) — также [http://localhost:5173/docs](http://localhost:5173/docs) (прокси на API).

## Разработка

Нужны **Go 1.27+**, **Node.js 22+** (web и `android/ui`) и живой **PostgreSQL**. В GitHub Actions для сборки UI тот же Node 22 (`setup-node`); сами экшены (`checkout`, `setup-node` и остальные) работают на Node 24.

Для локальной разработки поднимите Postgres, например контейнер `buhgalter-pg-dev` на `127.0.0.1:5432`, и задайте `BUHGALTER_DATABASE_URL` в `.env`.

```bash
make dev-server   # API без встроенного фронта
make dev-web      # фронтенд на http://localhost:5173
```

```bash
make prepare      # fmt, lint, svelte-check, генерация и копии (sqlc, OpenAPI, UI i18n, иконки)
make test         # go test + web vitest + android vitest + web e2e
make test-unit    # то же без e2e
make test-e2e-web
make lint         # lint без автофикса: Go, web, android/ui
make ci           # проверки без автофикса + тесты + build + docker-build
make clear        # очистка БД, логов, бэкапов и артефактов сборки
```

| Команда                           | Описание                              |
| --------------------------------- | ------------------------------------- |
| `make download-bank-logos`        | Логотипы банков                       |
| `make download-marketplace-logos` | Логотипы маркетплейсов для категорий  |
| `make generate-category-icons`    | SVG иконок категорий                  |
| `make sqlc`                       | Регенерация Go из `server/queries/`   |
| `make build-arm`                  | linux/arm64 бинарник (Raspberry Pi)   |
| `make android-sync`               | Сборка Android UI + `cap sync`        |
| `make android-apk`                | Debug APK                             |
| `make android-apk-release`        | Release APK (universal + per-ABI)     |
| `make android-install`            | Сборка debug и установка через adb    |
| `make android-install-release`    | Сборка release и установка universal APK через adb |

## Лицензия

[MIT License](LICENSE) — Copyright (c) 2026 kai-zer-ru
