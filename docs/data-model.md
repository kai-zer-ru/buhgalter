# Модель данных

Схема БД — **SQLite**. Источник правды по миграциям: `server/internal/db/migrations/` (goose).  
Снимок для [sqlc](https://sqlc.dev): `server/schema.sql` (обновлять после каждой миграции).

Доступ к данным в production-коде — через [sqlc](https://sqlc.dev)-запросы в `server/queries/`, без ORM.  
Правила размещения SQL: [sql-access.md](sql-access.md).

## Диаграмма

Основные таблицы из `server/schema.sql` (актуальный снимок для sqlc):

```mermaid
erDiagram
    system_settings {
        INTEGER id "PK CHECK id=1"
        INTEGER is_configured
        TEXT notification_secret_key
        TEXT app_version
    }

    feature_flags {
        TEXT key PK
        INTEGER enabled
        TEXT updated_at
    }

    users {
        TEXT id PK
        TEXT login UK
        TEXT kind "person|household"
        TEXT language
        TEXT timezone
        TEXT currency
        TEXT theme "light|dark|system"
        INTEGER is_admin
        TEXT status
    }

    households {
        TEXT id PK
        TEXT name
        TEXT kind "family|team"
        TEXT owner_user_id
        TEXT principal_user_id UK
    }

    household_members {
        TEXT household_id
        TEXT user_id UK
        TEXT role "owner|member"
    }

    household_invites {
        TEXT code UK
        TEXT status "pending|used|revoked"
        TEXT expires_at
    }

    sessions {
        TEXT id PK
        TEXT token_hash UK
        TEXT expires_at
    }

    api_tokens {
        TEXT id PK
        TEXT name
        TEXT token_hash UK
        TEXT token_prefix
    }

    banks {
        TEXT id PK
        TEXT name
        TEXT icon_path
    }

    accounts {
        TEXT type "cash|bank|credit_card"
        TEXT currency
        TEXT status "active|archived|deleted"
        INTEGER is_primary
        INTEGER initial_balance
        TEXT original_owner_user_id "кто отдал счёт в семью"
        TEXT user_id "принципал: человек или household-user"
    }

    categories {
        TEXT type "income|expense"
        INTEGER is_primary
        INTEGER is_system
    }

    subcategories {
        TEXT name
        INTEGER sort_order
    }

    merchants {
        TEXT name
        TEXT icon
    }

    merchant_aliases {
        TEXT name
        TEXT merchant_id
    }

    tags {
        TEXT name
    }

    transactions {
        TEXT type "income|expense|transfer"
        TEXT kind "manual|future"
        INTEGER amount
        INTEGER affects_balance
        TEXT transfer_group_id
        TEXT merchant_id
        TEXT created_by_user_id "кто создал; user_id — принципал строки"
    }

    user_change_events {
        INTEGER id PK
        TEXT entity_type "transaction"
        TEXT entity_id
        TEXT action "created|updated|deleted"
        TEXT occurred_at
    }

    transaction_tags {
        TEXT transaction_id
        TEXT tag_id
    }

    transaction_templates {
        TEXT type "income|expense|transfer"
        INTEGER amount "nullable"
        INTEGER sort_order
        TEXT merchant_id
    }

    transaction_template_tags {
        TEXT template_id
        TEXT tag_id
    }

    category_rules {
        TEXT kind "category_account|text_category"
        TEXT pattern "text_category only"
        TEXT default_account_id "category_account only"
        INTEGER priority
    }

    subscriptions {
        TEXT name
        TEXT period "week|two_weeks|month|quarter|half_year|year"
        TEXT next_run_at
        TEXT upcoming_run_ats "JSON[3] UTC"
    }

    recurring_operations {
        TEXT type "income|expense"
        TEXT period "week|two_weeks|month|year"
        TEXT time_local "HH:MM"
        TEXT next_run_at
    }

    budgets {
        TEXT scope "category|subcategory|all_expense|all_income"
        TEXT month "YYYY-MM"
        INTEGER copy_forward
        INTEGER amount
        INTEGER alert_at_percent "default 90"
        INTEGER is_active
    }

    budget_periods {
        TEXT period_start
        INTEGER planned_amount
        INTEGER rollover_amount
    }

    budget_alert_sent {
        INTEGER threshold_percent
    }

    password_reset_requests {
        TEXT user_id UK
        TEXT dismissed_at
    }

    debtors {
        TEXT name
    }

    debts {
        TEXT direction "lent|borrowed"
        INTEGER affects_balance
        INTEGER is_settled
        TEXT debt_date
        TEXT due_date
    }

    debt_transactions {
        TEXT role "open|settle"
    }

    credits {
        TEXT payment_interval "month|week|two_weeks|manual"
        TEXT status "active|closed"
        INTEGER added_retroactively
    }

    credit_payments {
        TEXT kind "scheduled|early|auto|retroactive"
        INTEGER is_applied
        INTEGER exclude_from_stats
    }

    import_idempotency {
        TEXT idempotency_key
        TEXT response_json
    }

    import_jobs {
        TEXT status "queued|running|done|failed"
        TEXT report_json
    }

    notification_settings {
        INTEGER telegram_enabled
        INTEGER max_enabled
        TEXT max_provider "a161|official"
        TEXT notification_time_local "HH:MM"
    }

    notification_log {
        TEXT trigger_type
        TEXT channel
        TEXT dedup_date
        TEXT status "sent|error"
    }

    notification_templates {
        TEXT trigger_type
        TEXT template
    }

    budgets {
        TEXT scope "category|subcategory|all_expense|all_income"
        TEXT month "YYYY-MM"
        INTEGER copy_forward
        INTEGER amount
        INTEGER alert_at_percent "default 90"
        INTEGER is_active
    }

    budget_periods {
        TEXT period_start
        INTEGER planned_amount
        INTEGER rollover_amount
    }

    budget_alert_sent {
        INTEGER threshold_percent
    }

    users ||--o{ budgets : owns
    budgets ||--o{ budget_periods : has
    budgets ||--o{ budget_alert_sent : alerts
    categories ||--o{ budgets : category_id
    subcategories ||--o{ budgets : subcategory_id
    accounts ||--o{ budgets : account_id

    users ||--o{ sessions : has
    users ||--o{ api_tokens : has
    users ||--o{ accounts : owns
    users ||--o{ categories : owns
    users ||--o{ merchants : owns
    users ||--o{ tags : owns
    users ||--o{ transactions : owns
    users ||--o{ subscriptions : owns
    users ||--o{ recurring_operations : owns
    users ||--o{ budgets : owns
    users ||--o| password_reset_requests : "pending reset"
    users ||--o{ debtors : owns
    users ||--o{ debts : owns
    users ||--o{ credits : owns
    users ||--o| notification_settings : owns
    users ||--o{ notification_templates : owns
    users ||--o{ notification_log : owns
    users ||--o{ import_idempotency : owns
    users ||--o{ import_jobs : owns

    banks ||--o{ accounts : bank_id
    categories ||--o{ subcategories : has
    categories ||--o{ transactions : category_id
    subcategories ||--o{ transactions : subcategory_id
    merchants ||--o{ transactions : merchant_id
    merchants ||--o{ merchant_aliases : has
    transactions ||--o{ transaction_tags : has
    users ||--o{ user_change_events : owns
    tags ||--o{ transaction_tags : has
    users ||--o{ transaction_templates : owns
    transaction_templates ||--o{ transaction_template_tags : has
    tags ||--o{ transaction_template_tags : has
    users ||--o{ category_rules : owns
    categories ||--o{ category_rules : category_id
    subcategories ||--o{ category_rules : subcategory_id
    accounts ||--o{ category_rules : default_account_id
    accounts ||--o{ transactions : account_id
    accounts ||--o{ transactions : transfer_account_id
    accounts ||--o{ credits : debit_account_id

    budgets ||--o{ budget_periods : has
    budgets ||--o{ budget_alert_sent : alerts
    categories ||--o{ budgets : category_id
    subcategories ||--o{ budgets : subcategory_id
    accounts ||--o{ budgets : account_id

    debtors ||--o{ debts : has
    debts ||--o{ debt_transactions : links
    debt_transactions }o--|| transactions : transaction_id
    debts ||--o| transactions : "transaction_id legacy"

    credits ||--o{ credit_payments : has
    credit_payments }o--o| transactions : transaction_id
```

`system_settings` — глобальная строка `id = 1`, без `user_id`.  
`receipt_proverkacheka_token` (v1.10) — зашифрованный токен [proverkacheka.com](https://proverkacheka.com/) для состава чека; в `GET /admin/settings` только `receipt_api_token_set`, не значение ([receipt-scanner.md](receipt-scanner.md)).  
`users.theme`: `light` | `dark` | `system` («Как на устройстве»); **default `system`** у новых пользователей (`schema.sql`, `InsertUser`). В UI resolved light/dark через `prefers-color-scheme`.  
**Сброс учёта:** `DELETE /api/v1/user/data` удаляет ledger пользователя (счета, операции, долги, кредиты, бюджеты, подписки, периодические операции, магазины, теги, шаблоны, категории, журнал уведомлений, задания импорта) и заново создаёт категории по умолчанию. Не трогает профиль, пароль, сессии, API-токены и настройки каналов уведомлений.  
Переводы: две ноги в `transactions` с общим `transfer_group_id` (самоссылка, не отдельная таблица).

## Магазины

У магазина одно основное имя (`merchants.name`) и алиасы (`merchant_aliases`, уникальны в пределах пользователя). Сравнение имён — trim и `EqualFold`. В журнале и в `merchant_name` операции видно только основное имя. Объединение переписывает `transactions.merchant_id` на магазин-цель и удаляет источники; имя и иконка цели не меняются.

## Категории и иконки

Категории и подкатегории хранят поле `icon` — строковый ID из каталога [`data/category_icons.json`](../data/category_icons.json) (не FK в БД).

Подробно: [categories-and-icons.md](categories-and-icons.md).

## Операции и переводы

- Пара перевода: `transfer_group_id`, исходящая нога — первая по `created_at`.
- Создание перевода — в одной транзакции БД (`BeginTx` + откат при ошибке второй ноги).
- **Комиссия (v1.1 / v1.4.1):** опциональное поле `commission` при создании/изменении перевода; отдельная нога `expense` на счёте-источнике в системной категории «Комиссия» и в валюте этого счёта. В списках нога скрыта; сумма агрегируется в `commission` / `commission_display` на ногах перевода. Самостоятельные UPDATE/DELETE ноги комиссии — `ERR_COMMISSION_LINKED`.
- **Обмен (v1.11):** разные валюты счетов — обязателен `to_amount` (нога зачисления); одинаковые — `to_amount` отсутствует или равен `amount`. Курс в ответе не хранится, считается из двух сумм. См. [multicurrency.md](../roadmap/multicurrency.md).
- В API-ответах: `transfer_account_name`, `transfer_is_out`, `commission`, `commission_display`, `to_amount`, `from_currency`, `to_currency`, `rate` (вычисляемые/агрегированные поля).
- UI: [transactions-display.md](transactions-display.md).
- **Чеки (54-ФЗ):** `store_id` (точка чека), `merchant_id` (каталог магазинов), `receipt_import_id`, `receipt_item_index`; см. [receipt-scanner.md](receipt-scanner.md).

## Магазины и чеки

- `stores` — точки из чека (`name`, `name_normalized`); уникальность `(user_id, name_normalized)`; без отдельного CRUD в UI. Import и attach по-прежнему делают getOrCreate и пишут `store_id` (в том числе `receipt_imports.store_id`). Каталог для журнала, фильтра и блока «По магазинам» — `merchants`: чек ставит `merchant_id` по имени точки. Пустое имя магазин не создаёт; совпадение основного имени или алиаса берёт существующий магазин. `GET /stores` не копирует `merchants`. Сохранение расхода с магазином не создаёт строку `stores`. Уже импортированные расходы не переносятся.
- `receipt_imports` — один чек на запись; fiscal-ключ, `payload_json` (нормализованный снимок preview, v1.10 — proverkacheka), `fns_check_url`; dedup при **import**; при **attach** — reuse по fiscal key.
- `receipt_import_item_categories` — категория/подкатегория по индексу позиции чека. Import и attach пишут сюда строки и оставляют одну операцию на чек (`receipt_item_index` пустой).
- `receipt_fiscal_previews` — кэш ответа proverkacheka по `(user_id, fn, i, fp)`; `result_json` (`ParsedReceipt`), `fetched_at`; заполняется при успешном preview, чтобы не дергать API повторно.
- Новый import — одна операция на `receipt_import_id`. Старый import мог завести операцию на позицию (`receipt_item_index`); такие строки остаются.
- **Лента изменений (v1.5.2):** таблица `user_change_events` (триггеры на INSERT/UPDATE/DELETE `transactions`). Android при sync запрашивает `GET /sync/transaction-changes?since_id=` и патчит кеш списков по id — добавление, правку и удаление операции, в том числе старой, которую полный прогрев страницы 1 не перечитывает. Счётчик `meta.total` эта лента не увеличивает для строки старше страницы и для входящей ноги перевода.

## Долги и операции

- **Один должник — одно направление:** у человека не может быть одновременно активных (`is_settled=0`) долгов `lent` и `borrowed` → **409 Conflict**.
- `debts.transaction_id` — ссылка на начальную (`open`) операцию; полный список — в `debt_transactions`.
- `debts.currency` — валюта долга (со счёта открытия, иначе профиль). Погашение только на счёт той же валюты (`ERR_CURRENCY_MISMATCH`).
- `POST /debts/{id}/settle`: `affects_balance` и `account_id` в теле запроса **не зависят** от флага долга при создании. При `affects_balance=true` — обратная операция на указанном счёте; при `false` — долг закрывается (или уменьшается) без операции по счёту.
- `DELETE /debts/{id}` — каскадно снимает связи и удаляет привязанные `transactions`.
- `DELETE /transactions/{id}` для начальной (`open`) операции — удаляет долг, если это единственная связанная операция; иначе **409 Conflict**.
- `DELETE /transactions/{id}` для операции погашения (`settle`) — пересчитывает остаток долга и баланс счёта.

## Уведомления

- `notification_settings.trigger_negative_balance` — дописывать суффикс о недостатке средств к исходящим напоминаниям (кредит, плановый расход/перевод, долг «я должен»).
- `notification_settings.trigger_budget` — уведомления `budget_threshold` при достижении порога лимита (см. [budget.md](budget.md)).
- `notification_templates.trigger_type` включает `balance_shortfall` — шаблон суффикса с placeholder `{amount}` (недостающая сумма); редактирование в API/UI только при включённом связанном переключателе в блоке «Типы уведомлений» (долги → `debt_*`, кредиты → `credit_payment`, и т.д.).
- Блокировка периодов и расписания при выключенном toggle — [notifications.md](notifications.md).
- Подробнее о недостатке средств: [balance-shortfall-notifications.md](../roadmap/balance-shortfall-notifications.md).

## Кредиты и операции

- `credits.credit_kind`: `consumer` | `mortgage` (ипотека: `property_price`, `down_payment`, сумма кредита = `property_price - down_payment`; потребкредит: опционально `principal_affects_balance` — доход на счёт при создании)
- `credits.paid_amount` не превышает `principal_amount` при создании, backfill ретро, автосписании и платеже; `repairMissingSchedule` для будущих слотов тратит не больше тела (ретро-прошлые слоты по-прежнему помечаются applied, как при создании)
- `credits.payment_interval`: `month` | `week` | `two_weeks` | `manual` (для ипотеки — только `month`)
- `credit_payments.kind`: `scheduled`, `auto`, `retroactive`; `early` — legacy
- График ипотеки: ежедневное начисление процентов; автоплатёж через `MonthlyPaymentMortgage`, ручной — через `monthly_payment` в create/preview (отдельный алгоритм, без отклонения «слишком высокого» платежа)
- График потребительского кредита: аннуитет с проверкой ручного `monthly_payment` (минимум — покрытие процентов, максимум — укладывание в срок)
- `POST /credits/schedule/preview` — предпросмотр графика без сохранения; ответ: `schedule_preview`, `calculated_monthly_payment`
- При создании с `added_retroactively`: прошлые платежи → `retroactive`; опционально `retroactive_debit_count` — последние N ретро-платежей со списанием на счёт (`transaction_id`, `exclude_from_stats=0`)
- `PATCH /credits/{id}/schedule` — правка сумм неоплаченных `scheduled` (v1.1)
- При старте: `RepairShortSchedules` дополняет неполные графики (миграция-маркер `020`); алгоритм как при создании — по `credit_kind` (ипотека с ежедневными процентами, не аннуитет потребкредита). То же при восстановлении пустого графика (`repairMissingSchedule`)
- `transactions.affects_balance` — `0` при завершении кредита «без учёта в балансе»
- Автосписание: `server/internal/scheduler` по `debit_time_local` в `users.timezone`; `transactions.transaction_date` — дата платежа + это время (UTC в БД)
- При старте: `EnsureCreditPaymentCategories` выравнивает категорию связанных с графиком операций на системную «Кредиты» (см. [credit-payment-link.md](../roadmap/credit-payment-link.md))

Подробнее: [ui-credits.md](ui-credits.md).

## Импорт

- `import_jobs`: после успешной записи журнала статус `done` пишется с retry на `SQLITE_BUSY`; realtime/кеш — только если `done` сохранился. Неуспешный persist `done` не переводит джобу в `failed`.
- `import_idempotency`: ключ занимается до импорта (`UNIQUE (user_id, idempotency_key)`); пустой `response_json` — in-flight, затем UPDATE готового report.

## Счета

| Поле | Описание |
|------|----------|
| `accounts.type` | `cash`, `bank`, `credit_card` |
| `accounts.currency` | код из allowlist (`GET /currencies`); при создании без поля — валюта профиля; смена при операциях/связях — `ERR_ACCOUNT_CURRENCY_LOCKED` |
| `accounts.initial_balance` | начальный остаток, копейки в валюте счёта; фиксируется при создании и при явном изменении в форме редактирования |
| `accounts.current_balance` | текущий баланс, копейки; денормализация, пересчитывается пакетом `accountbalance` |
| `accounts.credit_limit` | лимит кредитной карты, копейки; только для `credit_card`; смена после создания — только `PUT /accounts/{id}/credit-limit` (с корректировкой `initial_balance`, см. [ui-credit-cards.md](ui-credit-cards.md)). Перевод **на** карту может сделать `balance > credit_limit` |
| `accounts.payment_account_id` | счёт по умолчанию для переводов на карту (опционально); та же валюта, иначе `ERR_CURRENCY_MISMATCH` |
| `accounts.auto_topup_*` | автопополнение bank-счёта — см. [balance-maintenance.md](balance-maintenance.md) |
| `accounts.status` | `active`, `archived`, `deleted` |
| `accounts.is_primary` | `1` — основной счёт среди активных `cash`/`bank`; не более одного на пользователя; **кредитная карта основным быть не может**; семейный счёт (`user_id` принципала группы) основным не бывает |
| `accounts.original_owner_user_id` | Кто отдал личный счёт в семью через `POST /accounts/{id}/share`; `null` у счёта, созданного сразу с `shared: true`, и после unshare/dissolve |
| `transactions.created_by_user_id` | Пользователь, создавший операцию; `transactions.user_id` — принципал (личный или household) |
| `POST /accounts/{id}/archive` | см. [accounts-archive-delete.md](accounts-archive-delete.md) |
| `DELETE /accounts/{id}` | см. [accounts-archive-delete.md](accounts-archive-delete.md) |
| API | `POST /api/v1/accounts/{id}/primary` (отклоняет `credit_card` — `ERR_ACCOUNT_PRIMARY_CREDIT_CARD`) |
| Миграция `042` | `042_primary_not_credit_card.sql` — снимает `is_primary` с `credit_card`; если у пользователя не осталось основного — назначает oldest active `cash`/`bank` |

### Начальный и текущий баланс

Два разных значения; путать их в UI нельзя.

| | `initial_balance` | `current_balance` (API: `balance`, `balance_display`) |
|---|-------------------|--------------------------------------------------------|
| Смысл | стартовая сумма на счёте | фактический остаток с учётом операций |
| Когда меняется | создание счёта; `PUT /accounts/{id}` с полем `initial_balance` | любая операция по счёту; после `PUT` с новым `initial_balance` — пересчёт (`accountbalance.Refresh`) |
| Формула | задаётся пользователем | `initial_balance` + доходы − расходы + входящие переводы − исходящие переводы (ручные операции, `affects_balance = 1`) |

**Форма редактирования** (`/accounts`, `/accounts/{id}`, Android-клиент): поле «Начальный баланс» заполняется из **`initial_balance`** ответа API, **не** из `balance_display`. На карточке и в шапке счёта по-прежнему показывается текущий баланс. Подстановка текущего баланса в поле начального приводит к порче `initial_balance` при сохранении без правок.

Подробнее о типе `credit_card`: [ui-credit-cards.md](ui-credit-cards.md).

## Бюджет

| Таблица | Назначение |
|---------|------------|
| `budgets` | Лимит на месяц (`month`): scope, сумма, `currency`, `copy_forward`, порог уведомления, `is_active` |
| `budget_periods` | Снимок на месяц: `planned_amount`, `rollover_amount` (rollover — post-MVP) |
| `budget_alert_sent` | Дедупликация уведомлений `budget_threshold` |

- Факт (`spent`) не денормализуется — запрос к `transactions` с теми же предикатами, что `StatsByCategory`.
- Уникальность: один активный бюджет на `(user_id, scope, category_id, subcategory_id, month, currency)` — без `account_id` (`064_budget_unique_currency.sql`).
- `spent` считает операции счетов с `accounts.currency = budgets.currency`. Смена `currency` через update запрещена.
- Период создаётся при сохранении бюджета и когда проход 1-го числа создаёт следующий месяц. Если записи ещё нет, `GET summary` создаёт её при чтении.

Подробнее: [budget.md](budget.md).

## Семья

Миграция `065_household.sql`; тип группы `households.kind` (`family` | `team`) — `067_household_kind.sql`. Человек (`users.kind = 'person'`) — не больше одной группы. Принципал семьи (`kind = 'household'`, логин `household:{id}`) владеет общими сущностями (`scope=household`). Подробнее: [household.md](household.md).

## Изоляция данных

Все пользовательские сущности имеют `user_id`. В каждом запросе обязателен фильтр `user_id = ?` из контекста авторизации. Для человека без семьи это его id; `AuthInfo.Scope` несёт household id, доменные запросы — `IN (owner_ids)`.

## Деньги и даты

| Поле | Тип в БД | Примечание |
|------|----------|------------|
| Суммы | `INTEGER` | минорные единицы (копейки) в валюте сущности; разные валюты не складывать |
| Даты/время | `TEXT` | UTC, `YYYY-MM-DD HH:MM:SS` в API |

## Пакеты и sqlc-запросы

| Сущность | Go-пакет | sqlc (`server/queries/`) | Статус |
|----------|----------|---------------------------|--------|
| accounts | `internal/account` | `accounts.sql` | sqlc |
| banks | `internal/bank` | `banks.sql` | sqlc |
| categories | `internal/category` | `categories.sql` | sqlc |
| transactions | `internal/transaction` | `transactions.sql` | sqlc |
| stores | `internal/store` | `stores.sql` | sqlc |
| receipt_imports | `internal/receipt` | `receipts.sql` | sqlc |
| receipt_fiscal_previews | `internal/receipt` | `receipt_fiscal_previews.sql` | sqlc |
| transactions | `internal/transaction` | `transactions.sql`, `user_change_events.sql` | sqlc |
| debtors, debts | `internal/debt` | `debts.sql` | sqlc |
| credits | `internal/credit` | `credits.sql` | sqlc |
| stats / search | `internal/stats` | `stats.sql` | sqlc |
| budgets | `internal/budget` | `budget.sql` | sqlc |
| recurring | `internal/recurring` | `recurring_operations.sql` | sqlc |
| subscriptions | `internal/subscription` | `subscriptions.sql` | sqlc |
| budget | `internal/budget` | `budget.sql` | sqlc |
| notifications | `internal/notify` | `notifications.sql` | sqlc |
| import / export | `internal/importexport` | `import.sql` | sqlc |
| users | `internal/auth`, `internal/user`, `internal/admin`, `internal/setup` | `users.sql` | sqlc |
| households | `internal/household` | `households.sql` | sqlc |
| sessions | `internal/auth` | `sessions.sql` | sqlc |
| api_tokens | `internal/auth`, `internal/user` | `api_tokens.sql` | sqlc |
| password_reset | `internal/auth` | `password_reset_requests.sql` | sqlc |
| system_settings | `internal/admin`, `internal/auth`, `internal/settingscache`, `internal/backup`, `internal/notify`, `internal/db`, `cmd/buhgalter`, `internal/setup` | `system_settings.sql` | sqlc |

Колонка «Статус»: **sqlc** — запросы в `server/queries/`; исключения — см. [sql-access.md](sql-access.md).

## Защита от SQL-инъекций

1. Параметризованные запросы — значения только через `?`.
2. sqlc — SQL в `.sql`-файлах, параметры типизированы.
3. Сортировка и фильтры — фиксированные варианты в коде, не с клиента.

## Обновление схемы

**Соглашение (с v1):** одна миграция goose — **одна таблица** (`CREATE` + индексы, или `ALTER` только её). Имя: `NNN_<table>.sql`.

1. Добавить миграцию в `server/internal/db/migrations/`.
2. Обновить `server/schema.sql`.
3. Добавить/изменить запросы в `server/queries/`.
4. `make sqlc` → закоммитить `server/internal/db/sqlc/`.

После первого стабильного релиза уже применённые миграции **не переписывать** — только новые файлы в конец цепочки.

## Миграции

Цепочка goose: `server/internal/db/migrations/` (нумерация `001_`, `002_`, …).

- Первые миграции `001`–`019` — по одной таблице на файл (`CREATE` + индексы).
- Дальше — `ALTER`, repair-маркеры и новые таблицы, например:
  - `020_repair_credit_schedules.sql` — repair неполных графиков при старте
  - `023_password_reset_requests.sql` — очередь сброса пароля
  - `026_recurring_operations.sql` — периодические операции
  - `024_`, `027_`, `028_` — поля кредитов, ипотеки, `accounts.current_balance`
  - `033_credit_card_accounts.sql` — тип счёта `credit_card`
  - `034_budgets.sql` … `039_budget_scope_unique.sql` — бюджет (см. [budget.md](budget.md))
  - `040_account_deleted_status.sql`, `041_account_auto_topup.sql` — удаление счетов, автопополнение
  - `042_primary_not_credit_card.sql` — кредитная карта не может быть основным счётом
  - `052_user_change_events.sql` — лента изменений операций для Android-sync
  - `056_merchant_aliases.sql` — алиасы магазина (v1.9.2). Номер занят этим релизом; чеки — `057`…`061`. Если версия 56 уже записана старой цепочкой чеков, таблицу создаёт `062_merchant_aliases_ensure.sql`
  - `063_account_currency.sql` — `accounts.currency` / `budgets.currency` / `debts.currency`, backfill из профиля (или счёта долга)
  - `064_budget_unique_currency.sql` — уникальность активного бюджета включает `currency`

Уже применённые миграции **не переписывать** — только новые файлы в конец цепочки. После каждой миграции обновлять `server/schema.sql` и при необходимости запускать `make sqlc`.
