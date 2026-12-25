# Документация Бухгалтер

Справочники по установке, модели данных, соглашениям интерфейса и API. Стиль оформления — [style.md](style.md).

**Спецификация API:** [api/openapi.yaml](api/openapi.yaml) (интерактивно — `/docs` на запущенном сервере).

История изменений по версиям — [CHANGELOG.md](../CHANGELOG.md). Последний релиз: [release-notes-v1.11.5.md](release-notes-v1.11.5.md).

---

## Установка и эксплуатация

| Документ | Описание |
|----------|----------|
| [install/manual.md](install/manual.md) | Сборка и запуск бинарника |
| [install/docker.md](install/docker.md) | Docker и compose |
| [install/nginx.md](install/nginx.md) | Reverse proxy и HTTPS |
| [android-client.md](android-client.md) | Android-приложение: обзор |
| [android-client-ui.md](android-client-ui.md) | Android: интерфейс и навигация |
| [android-client-platform.md](android-client-platform.md) | Android: вход, офлайн, виджеты, перехват уведомлений, i18n, discovery, логи, сборка |
| [android-client-receipts.md](android-client-receipts.md) | Android: сканер чеков |
| [../roadmap/android-demo-login.md](../roadmap/android-demo-login.md) | Демо-вход Android: кнопка на экране адреса и выбора входа (v1.10) |

Краткий обзор и переменные окружения — в [README.md](../README.md) в корне репозитория.

---

## Данные

| Документ | Описание |
|----------|----------|
| [data-model.md](data-model.md) | Схема БД, миграции, связи сущностей |
| [sql-access.md](sql-access.md) | Где писать SQL: sqlc vs inline, исключения, миграция legacy |
| [subscriptions.md](subscriptions.md) | Подписки |
| [../roadmap/credit-payment-link.md](../roadmap/credit-payment-link.md) | Привязка операции к оплате кредита |
| [categories-and-icons.md](categories-and-icons.md) | Категории, подкатегории, иконки |
| [budget.md](budget.md) | Бюджет: помесячные лимиты, копирование, план vs факт, API |
| [../roadmap/budget-post-mvp.md](../roadmap/budget-post-mvp.md) | (план v1.12) Бюджет: rollover, прогноз ожидаемых расходов, конверты |
| [transactions-display.md](transactions-display.md) | Отображение операций в UI и API |
| [receipt-scanner.md](receipt-scanner.md) | Чеки 54-ФЗ: импорт, прикрепление, proverkacheka (v1.10) |
| [receipt-scanner-proverkacheka.md](receipt-scanner-proverkacheka.md) | Интеграция API (dev) |
| [../roadmap/transaction-templates.md](../roadmap/transaction-templates.md) | Шаблоны операций для быстрого добавления |
| [../roadmap/multicurrency.md](../roadmap/multicurrency.md) | (v1.11.0) Валюта счёта, обмен, итоги по валютам без смешения |
| [household.md](household.md) | Семья / команда (`kind`): группа, инвайты, общие счета, бейджи и scope в UI (web + Android) |
| [../roadmap/team-collaboration.md](../roadmap/team-collaboration.md) | (v1.11) Семья / команда (реализовано) |
| [../roadmap/transaction-enrichment.md](../roadmap/transaction-enrichment.md) | (план) Теги, контрагент, split, вложения |
| [deposit.md](deposit.md) | Накопления `deposit`: вклад, опциональная цель, проценты; не входят в общий баланс |
| [../roadmap/savings-reports-import.md](../roadmap/savings-reports-import.md) | (план) PDF-отчёты |
| [wallets-archive-delete.md](wallets-archive-delete.md) | Архивация, мягкое удаление счётов, автоперевод остатка |
| [balance-maintenance.md](balance-maintenance.md) | Автопополнение банковских счетов по порогу баланса |

---

## UI-соглашения

Общие правила интерфейса — для разработчиков и при добавлении новых экранов.

| Документ | Описание |
|----------|----------|
| [date-time-display.md](date-time-display.md) | Форматы даты/времени и DateTimePicker |
| [ui-visual-style.md](ui-visual-style.md) | Визуальный стиль веба: группы, списки-карточки, бейджи, формы |
| [ui-dialogs.md](ui-dialogs.md) | Диалоги, подтверждения, Esc |
| [ui-navigation.md](ui-navigation.md) | Хлебные крошки и кликабельные сущности |
| [ui-row-actions.md](ui-row-actions.md) | Меню «⋯» в строках и спойлер фильтров |
| [ui-stable-layout.md](ui-stable-layout.md) | Стабильная шапка и вкладки |
| [ui-empty-states.md](ui-empty-states.md) | Пустые состояния |
| [ui-table-columns.md](ui-table-columns.md) | Порядок колонок таблиц |
| [ui-pagination.md](ui-pagination.md) | Постраничная навигация (`TransactionPagination`) |
| [ui-toast.md](ui-toast.md) | In-app toast (успех, ошибка, предупреждение) |
| [ui-sveltekit-checks.md](ui-sveltekit-checks.md) | `resolve` / typed routes, vitest-моки, частые поломки check |
| [ui-stats.md](ui-stats.md) | Страница `/stats`: сводка, нетто-капитал, графики (web), таблицы |
| [../roadmap/stats-charts-net-worth.md](../roadmap/stats-charts-net-worth.md) | Нетто-капитал и графики /stats (спека; реализовано в v1.8.0) |
| [ui-budget.md](ui-budget.md) | Страница `/budget`, форма, копирование, виджет на главной (спойлер категорий) |
| [ui-credits.md](ui-credits.md) | Страницы кредитов |
| [ui-credit-cards.md](ui-credit-cards.md) | Кредитные карты (тип счёта) |
| [ui-balance-maintenance.md](ui-balance-maintenance.md) | Автопополнение банковского счёта |

---

## API, кеш и импорт

| Документ | Описание |
|----------|----------|
| [api/openapi.yaml](api/openapi.yaml) | OpenAPI v2 |
| [api/authentication.md](api/authentication.md) | Сессии, API-токены, сброс пароля |
| [api/user-status.md](api/user-status.md) | Статус пользователя, модерация, блокировка |
| [notifications.md](notifications.md) | Уведомления: настройки, периоды, шаблоны, блокировка UI/API |
| [../roadmap/balance-shortfall-notifications.md](../roadmap/balance-shortfall-notifications.md) | Недостаток средств в тексте уведомлений |
| [ui-api-cache.md](ui-api-cache.md) | Кеш GET на сервере; SWR ref-cache на вебе/Android; мутации и realtime |
| [../roadmap/realtime-updates.md](../roadmap/realtime-updates.md) | Живые обновления UI: WebSocket на вебе (v1.7.0); Android — SWR |
| [import/cubux.md](import/cubux.md) | Импорт и экспорт формата Cubux |
| [import/buhgalter.md](import/buhgalter.md) | Нативный секционный CSV: полный перенос учёта между инстансами |
| [category-rules.md](category-rules.md) | Правила категорий: category→wallet, text→category, inbox, evaluate |
| [../roadmap/category-rules-inbox.md](../roadmap/category-rules-inbox.md) | Спека правил и inbox (реализовано в v1.8.0) |
| [feature-toggles.md](feature-toggles.md) | Флаги модулей в админке; чеклист для новых фич |
| [subscriptions.md](subscriptions.md) | Подписки: API, UI, уведомления, плановый остаток, привязка и очередь |
| [release-notes-v1.11.5.md](release-notes-v1.11.5.md) | Release notes v1.11.5: одна операция на чек, пуш Яндекс Банка с кешбэком Плюса, длинное имя магазина в списке |
| [release-notes-v1.11.4.md](release-notes-v1.11.4.md) | Release notes v1.11.4: Android — Альфа `RUR`, «Последние операции» на главной после сохранения |
| [release-notes-v1.11.3.md](release-notes-v1.11.3.md) | Release notes v1.11.3: пополнение кредитки сверх лимита, тексты ошибок API, перехват «Возврат» и категория черновика |
| [release-notes-v1.11.2.md](release-notes-v1.11.2.md) | Release notes v1.11.2: исправления перехвата уведомлений, сканера чеков, кредита и бюджета; кнопки и подсказки интерфейса |
| [release-notes-v1.11.1.md](release-notes-v1.11.1.md) | Release notes v1.11.1: Android — перехват уведомлений нового приложения ВБ Банка |
| [release-notes-v1.11.0.md](release-notes-v1.11.0.md) | Release notes v1.11.0: семья / команда, валюта счёта, редизайн веба и Android |
| [release-notes-v1.10.1.md](release-notes-v1.10.1.md) | Release notes v1.10.1: Android — окно «Изменить время» у края экрана, выбор времени по тапу |
| [release-notes-v1.10.0.md](release-notes-v1.10.0.md) | Release notes v1.10.0: сканер чеков, демо-вход Android, время платежа кредита |
| [release-notes-v1.9.2.md](release-notes-v1.9.2.md) | Release notes v1.9.2: алиасы магазинов, кнопки в шаблоне, экспорт без format |
| [release-notes-v1.9.1.md](release-notes-v1.9.1.md) | Release notes v1.9.1: Android harden перехвата (шторка, СБП WB, по/от/пара) |
| [release-notes-v1.9.0.md](release-notes-v1.9.0.md) | Release notes v1.9.0: кнопки TG/MAX, UX polish, Android шторка/парсер |
| [release-notes-v1.8.0.md](release-notes-v1.8.0.md) | Release notes v1.8.0: нетто/графики, правила категорий, inbox, Android bindings |
| [release-notes-v1.7.1.md](release-notes-v1.7.1.md) | Release notes v1.7.1: надёжность учёта, безопасность, кеш, Android |
| [release-notes-v1.7.0.md](release-notes-v1.7.0.md) | Release notes v1.7.0: realtime, подписки, Android SMS/версии |
