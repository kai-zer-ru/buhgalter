# Архивация и удаление счётов

Реализовано в v1.3.0.

Связанные документы: [data-model.md](data-model.md), [ui-dialogs.md](ui-dialogs.md), [ui-row-actions.md](ui-row-actions.md), [ui-credit-cards.md](ui-credit-cards.md), [transactions-display.md](transactions-display.md), [api/openapi.yaml](api/openapi.yaml).

**Открытый gap (v1.10.0):** при архивации/удалении подписки, периодические, плановые операции и кредиты на этом счёте пока не переносятся и не приостанавливаются; scheduler может писать на `archived`/`deleted`. Целевая политика — [roadmap/account-inactive-future-flows.md](../roadmap/account-inactive-future-flows.md). После реализации правила войдут в этот документ.

---

## Статусы счёта

| `wallets.status` | Поведение |
|-------------------|-----------|
| `active` | обычная работа |
| `archived` | счёт в архиве; операции в истории; **новые операции недоступны**; вкладка «Архивные» на `/wallets` |
| `deleted` | мягкое удаление; операции и история сохраняются; вкладка «Удалённые»; просмотр по `/wallets/{id}` |

Архив и удаление **не удаляют** строки операций из БД.

---

## Правила по типу счёта

### `cash` / `bank` / `deposit`

| Действие | Остаток `balance > 0` | Остаток `balance = 0` |
|----------|------------------------|------------------------|
| Архивация | обязателен автоперевод остатка на другой активный счёт | простое подтверждение |
| Удаление | то же | простое подтверждение |

Перед сменой статуса сервер создаёт **перевод** всей суммы остатка в той же транзакции, что и смена статуса (ошибка до commit откатит и перевод, и статус):

- категория **«Перевод»**;
- комментарий `Архивация счёта "{name}"` или `Удаление счёта "{name}"`;
- параметр API `transfer_to_wallet_id` (query или JSON body).

Сумма перевода — `max(current_balance, пересчёт по операциям)`; в UI отображается через `MoneyDisplay` в валюте счёта.

Счёт-приёмник должен быть той же валюты, иначе `400` (`ERR_CURRENCY_MISMATCH`). Без `transfer_to_wallet_id` при положительном остатке API вернёт `400` (`ERR_WALLET_TRANSFER_REQUIRED`).

### `credit_card`

| Действие | Перевод | Условие |
|----------|---------|---------|
| Архивация / удаление | **не выполняется** | только при **полном погашении**: `balance >= credit_limit` |

При непогашенной карте — `400` (`ERR_CREDIT_CARD_ARCHIVE_NOT_FULLY_PAID`). Подробнее о балансе карты — [ui-credit-cards.md](ui-credit-cards.md).

---

## API

| Метод | Назначение |
|-------|------------|
| `POST /api/v2/wallets/{id}/archive` | `status → archived` |
| `DELETE /api/v2/wallets/{id}` | `status → deleted` (soft-delete) |
| `POST /api/v2/wallets/{id}/unarchive` | восстановление из архива |

Оба endpoint (`archive`, `delete`) принимают опциональный `transfer_to_wallet_id` для `cash` / `bank` / `deposit` с остатком. Приёмник — активный счёт той же валюты: `cash`, `bank` или другой `deposit`.

Схема и коды ошибок — [api/openapi.yaml](api/openapi.yaml).

---

## UI

### Подтверждение

- `$lib/wallets/wallet-inactive-prompt.ts` — `promptArchiveWallet()`, `promptDeleteWallet()`;
- `$lib/wallets/wallet-transfer-confirm.ts` + `WalletTransferConfirmDialog.svelte` — выбор счёта-приёмника при остатке;
- подключение в `routes/+layout.svelte`.

**Счёт по умолчанию** в селекте перевода: основной (`is_primary`); если архивируется/удаляется он же — первый в списке активных (`defaultTransferWalletId`).

Точки входа: меню «⋯» на `/wallets` и на `/wallets/[id]` — см. [ui-row-actions.md](ui-row-actions.md).

### Удалённый счёт (просмотр)

На `/wallets/{id}` при `status = deleted`:

- редактирование счёта и шапочные действия скрыты;
- в меню операций — только **«Повторить»** (без изменить / удалить / «Сделать периодической»);
- баннер `wallets.banner.deleted`.

В списке операций для счетов `archived` / `deleted` — суффиксы «(архив)» / «(удалён)» в `TransactionWalletCell` ([transactions-display.md](transactions-display.md)).

### i18n (основные ключи)

- `wallets.confirm.archive`, `wallets.confirm.delete`
- `wallets.confirm.archiveWithBalance.before` / `.after`, `wallets.confirm.deleteWithBalance.before` / `.after`
- `wallets.confirm.transferTo`, `wallets.confirm.inactiveNoTargets`
- `wallets.confirm.creditCardNotFullyPaid`
- `errors.ERR_WALLET_TRANSFER_REQUIRED`, `errors.ERR_CREDIT_CARD_ARCHIVE_NOT_FULLY_PAID`

Паттерн диалогов и Esc — [ui-dialogs.md](ui-dialogs.md).

---

## Сервер (реализация)

| Файл | Назначение |
|------|------------|
| `server/internal/http_server/wallet_archive.go` | `POST .../archive` |
| `server/internal/http_server/wallet_delete.go` | `DELETE .../{id}` |
| `server/internal/http_server/wallet_inactive_transfer.go` | перевод остатка, `transfer_to_wallet_id` |
| `server/internal/wallet/wallet.go` | `SetStatus`, `ValidateCreditCardFullyPaid`, soft-delete |
| `server/internal/transaction/transfer.go` | `CreateTransferForWalletDelete` |

Миграция статуса `deleted`: `040_account_deleted_status.sql`.

---

## Тесты

- `server/internal/http_server/tests/wallets_integration_test.go` — архив/удаление с переводом, кредитная карта, drift `current_balance`
- `server/internal/wallet/tests/wallet_delete_test.go` — `RequiresBalanceTransfer`, `ValidateCreditCardFullyPaid`
- `web/e2e/wallets-management.spec.ts` — архивация и удаление с выбором счёта-приёмника
- `web/src/lib/credit-card.test.ts` — `isCreditCardFullyPaid`
