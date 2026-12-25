# API — кеш GET-ответов

На **сервере** — in-memory кеш успешных `GET`. В **браузере** — in-memory TTL для банков + **localStorage SWR ref-cache** для всех `GET /api/v2/*` (мгновенный экран, фоновое обновление).

Связанные документы: [api/openapi.yaml](api/openapi.yaml). План уйти от фонового шторма GET — [realtime-updates.md](../roadmap/realtime-updates.md).

---

## Реализация

| Файл | Назначение |
|------|------------|
| `server/internal/api_cache/cache.go` | Хранилище, TTL, эпоха |
| `server/internal/api_cache/middleware.go` | Кеширование GET (`SetIfEpoch`), инвалидация при успешных POST/PUT/PATCH/DELETE (2xx) |
| `server/internal/http_server/server.go` | Подключение middleware к маршрутам API |

## TTL

| Тип данных | TTL |
|------------|-----|
| Справочники (`/banks`, `/categories`, `/debtors`, `/shops`, `/tags`, `/transaction-templates`) | 5 мин |
| Остальные GET (счета, дашборд, операции, статистика и т.д.) | 1 мин |

TTL — страховка; при **успешной** мутации (ответ 2xx) кеш пользователя сбрасывается сразу. Ошибки 4xx/5xx кеш не трогают — данные на сервере не менялись.

GET, начатый **до** мутации, не должен снова заполнить кеш **после** инвалидации: иначе следующий запрос до 1 мин отдаёт старый дашборд/список (операция «есть на одном экране и нет на другом»). У кеша есть **эпоха**: ответ GET кладётся через `SetIfEpoch` только если с момента miss не было `InvalidateUser` / `Clear`. На клиенте то же для in-flight GET и фонового SWR: `writeRefCache` пропускается, если за время запроса выросли `cacheEpoch` (`clearRefCache` или `invalidateRefCachePrefix`). На **вебе** foreground `fetchWithRefCache` при смене эпохи ещё и **не возвращает** stale body вызывающему коду — повторяет сеть.

## Кешируемые GET

- `GET /banks`, `GET /setup/status`
- Все авторизованные `GET` в `/api/v2/*` (кроме исключений ниже)

Ключ: `u:{user_id}:{path}?{query}` (для публичных — `g:...`).

## Без кеша

| Эндпоинт | Причина |
|----------|---------|
| `GET /health` | Диагностика |
| `GET /version/check` | Собственный кеш в `version_check` |
| `GET /export` | Файловая выгрузка |
| `POST .../preview`, `GET .../preview` | Разовые расчёты (в т.ч. `GET /budgets/spent-preview`) |
| `GET /import/jobs/{id}` | Статус меняется |
| `GET /admin/backups/jobs/{id}` | Статус меняется |
| `GET /admin/backups/jobs/current` | Статус меняется |
| `GET /restore/jobs/{id}` | Статус меняется; интерфейс статус не опрашивает — он приходит по `GET /restore/ws` |
| `GET /restore/jobs/current` | Статус меняется; интерфейс после перезагрузки берёт снимок с WebSocket |
| `GET /sync/transaction-changes` | Курсорная лента изменений операций; не должна отдавать устаревший пустой пакет |
| `GET /realtime` | WebSocket upgrade |
| `GET /restore/ws` | WebSocket восстановления БД |

На **клиенте** (ref-cache) дополнительно не кладутся в SWR: `GET /setup/status` (флаг регистрации на /login — иначе pre-mutation snapshot), `GET /version/check` (версия сборки сервера — иначе stale SWR + суточный throttle клиента фиксировали старый `current_version`), `GET /sync/transaction-changes` (курсор обрабатывается отдельно и патчит уже лежащие списки операций), `GET /realtime`. `GET /credits/{id}` и `GET /debtors/{id}` **кешируются** — офлайн-карточки в Android. Серверный кеш `GET /setup/status` остаётся; сброс при `PUT /admin/settings` и `PUT /admin/features`.

## Инвалидация

- Успешный (2xx) `POST` / `PUT` / `PATCH` / `DELETE` авторизованного пользователя — сброс всех ключей `u:{user_id}:*`
- Исключения на клиенте (`shouldInvalidateRefCacheOnWrite`): `POST /api/v2/import/jobs`, `POST /api/v2/admin/backups/run`, `POST /api/v2/admin/backups/restore` и `POST /api/v2/setup/restore` — кеш не сбрасывается (фоновая работа ещё не закончена); сброс после `done`/`failed` задачи. Пути `/api/v2/auth/*` (login/logout/register) — не soft-reload’ят открытые экраны (иначе после logout 401 → toast «Требуется авторизация»)
- `POST /setup`, restore — полная очистка кеша
- Logout, настройки, админка — через тот же middleware

## Клиент (браузер)

Два слоя:

| Слой | Что | TTL / поведение |
|------|-----|-----------------|
| In-memory | `GET /api/v2/banks` | 24 ч (`web/src/lib/api/cache.ts`) |
| **ref-cache (localStorage)** | `GET /api/v2/*` (кроме health, **setup/status**, export, preview, version, **sync/transaction-changes**, **realtime**) | **Stale-while-revalidate:** экран сразу из кеша, сеть в фоне. Включая `GET /credits/{id}` и `GET /debtors/{id}` (офлайн-карточки в Android). **Web:** при живом WebSocket (`GET /realtime`) фоновый revalidate на каждый GET **выключен**; иначе cooldown **60 с** + отложенный старт 3 с, скрытая вкладка не revalidate. **Android:** cooldown 60 с (сокет пока нет). |

Ключ ref-cache: `buhgalter.ref_cache.web.v1::{user_id}::{path}` — при смене пользователя старый кеш не читается. Очистка при logout и session expired.

Фоновое обновление: `refCacheUpdate` (path-aware) → страницы перезагружают только затронутый блок; `assignIfChanged` не триггерит лишний re-render при идентичном JSON. `writeRefCache` **не пишет** и не уведомляет UI, если `JSON.stringify(next) ===` уже лежащая в памяти строка; для `/api/v2/dashboard` дополнительно сравнение по стабильному отпечатку **без** полей `*_display` (шум форматирования).

**Инвалидация на клиенте:** любой успешный `POST` / `PUT` / `PATCH` / `DELETE` через `client.ts` сбрасывает in-memory TTL (`invalidateApiCache`), кроме `POST /api/v2/import/jobs` (сброс после `done`/`failed`) и `/api/v2/auth/*`. **Web** — полный сброс через `notifyRealtimeInvalidate()` (= `clearRefCache` + soft-reload `refCacheUpdate` с `path: '*'`); локальная мутация помечается `markLocalMutation`, поэтому WS-echo `invalidate` можно игнорировать (~1.5 с), а открытые экраны ledger всё равно перечитываются сразу, без ожидания сокета. In-flight `fetchWithRefCache`: если за время GET выросла `cacheEpoch`, ответ **не** отдаётся в UI как есть — сеть повторяется (discard + retry), иначе на экране остался бы pre-mutation снимок. **Не** писать счета из `ui/meta` в ключи SWR `/api/v2/wallets*` — у meta нет балансов (`0.00`), а при живом WebSocket фоновый revalidate выключен, и список счетов «застывает» на нулях. Офлайн-fallback формы читает meta через `readWalletsFromOfflineCache`, без записи в SWR. **Android** — `clearRefCache({ preserveAuthMe: true })` **оставляет** все persistable GET (дашборд, операции, долги, карточки должников/кредитов/счетов, статистика, словари, `/auth/me`); следующий онлайн-GET по этим путям форсирует сеть (`pendingNetworkRefresh`), офлайн продолжает читать снимок. После успешного online create/update/delete операции или перевода offline-обёртка дополнительно вызывает `touchLedgerAfterTransactionMutation` (сброс dashboard / `/wallets*`, чтобы `enrichWalletsWithCachedBalances` не накладывал pre-mutation баланс; списки `/transactions*` **не** стираются — иначе главная «Последние операции» остаётся без снимка, пока warm глушит reload, и офлайн-GET даёт пусто / «Загрузка…») + патч списков `applyCachedTransactionUpsert` / `Deleted` и `afterOnlineWrite` (soft-reload открытых экранов) — в том числе когда офлайн-очередь выключена. Исключение: `DELETE /api/v2/user/data` полностью сбрасывает ref-cache, иначе после сброса учёта остались бы старые снимки ledger. Списки кредитов после write **не** засеваются одним обновлённым кредитом (`onCreditUpdated` патчит только уже лежащий список); ручной sync обходит SWR и перечитывает GET с сервера. После прогрева Android запрашивает `GET /sync/transaction-changes` (курсор `since_id` в ref-cache) и патчит кеш операций по id — добавление/правка/удаление (в т.ч. старая операция, долг/кредит) подтягивается, даже если URL списка не входил в warm. Если `/wallets` пуст — заполнение из `ui/meta` (`seedWalletsFromUIMetaIfEmpty`) на **Android**; на вебе seed в SWR отключён (см. выше). Словари только перезаписываются свежим GET / `seedDictionariesFromUIMeta`. Дополнительно Android хранит профиль в `buhgalter.last_user.v1` (не привязан к URL сервера). `GET /debtors/{id}` кешируется и при miss собирается из списков долгов.

Прогрев при входе: `warmRefCache()` в фоне после `loadUser()`. Веб дополнительно открывает `GET /api/v2/realtime` (WebSocket). **Первый** `onopen` сокета сбрасывает ledger-пути (`/dashboard`, `/wallets*`, операции, бюджеты) и soft-reload — иначе SWR с прошлой сессии при живом сокете (revalidate выключен) мог показывать устаревшие балансы на главной, пока страница счёта уже взяла свежий `/wallets/{id}/balance`. По `invalidate` с **`hint_paths`** — сброс только этих путей в ref-cache и `refCacheUpdate` с `paths` (страницы soft-reload только совпадающие блоки). Без `hint_paths` — грубый `notifyRealtimeInvalidate` (полный `clearRefCache` + `path: '*'`). После reconnect — догон `GET /sync/transaction-changes` и soft-reload экрана. Запись `GET /dashboard` в ref-cache патчит сохранённые `/wallets*` и `/wallets/{id}/balance` (как на Android). `listWallets` / `getWallet` обогащают балансы из последнего dashboard. Импорт: события `import.progress` / `done` / `failed` по сокету; poll 1,2 с — fallback.

Реализация: `web/src/lib/ref-cache.ts`, `web/src/lib/realtime.ts`, хук в `client.ts` `request()`, `state-utils.ts` (`assignIfChanged`). План/детали — [realtime-updates.md](../roadmap/realtime-updates.md).

Иконки банков и категорий — статические файлы в `web/static/`, кешируются браузером.
