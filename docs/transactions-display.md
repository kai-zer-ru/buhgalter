# UI и API — отображение операций

Соглашения для списков операций, главной и ответов API по транзакциям. Реализация: `web/src/lib/transaction-display.ts`, `server/queries/transactions.sql`.

## Поля API (обогащение в SELECT, не колонки БД)

OpenAPI-схемы: [`Transaction`](api/openapi.yaml#/components/schemas/Transaction), [`WalletBalanceSummary`](api/openapi.yaml#/components/schemas/WalletBalanceSummary), [`Dashboard`](api/openapi.yaml#/components/schemas/Dashboard).

В ответах `Transaction` (списки, дашборд, `GET /transactions/{id}`):

| Поле | Тип | Описание |
|------|-----|----------|
| `wallet_name` | string | Имя счёта ноги (`wallets.name` по `wallet_id`) |
| `wallet_status` | string | Статус счёта ноги: `active` \| `archived` \| `deleted` |
| `transfer_wallet_name` | string | Имя второго счёта перевода (`JOIN` по `transfer_wallet_id`) |
| `transfer_wallet_status` | string | Статус второго счёта перевода |
| `transfer_is_out` | bool | Только для `type=transfer`: `true` — исходящая нога (первая в `transfer_group_id` по `created_at ASC`), `false` — входящая |
| `category_name`, `category_icon` | | Из `categories` |
| `category_is_system` | bool | `categories.is_system` — скрывает «Повторить» для дохода/расхода |
| `subcategory_name`, `subcategory_icon` | | Из `subcategories`; без подкатегории `subcategory_icon` пустой |
| `amount_display` | string | `"1234.56"` для UI |
| `commission` | integer | Только для `type=transfer`: комиссия в копейках (сумма ноги `expense` в группе) |
| `commission_display` | string | Отформатированная комиссия (если `commission > 0`) |
| `credit_payment_linked` | bool | `true` — операция привязана к платежу по кредиту. Полный `PUT /transactions/{id}` запрещён. Час и минута этой операции — `PUT /transactions/{id}/time` (календарный день тот же, `debit_time_local` кредита не меняется) |
| `interest_accrual` | bool | `true` — начисление процентов по накоплению. Полная правка запрещена; сумму и время можно поправить, календарный день шага не меняется. Удаление помечает шаг пропущенным |
| `interest_period_from`, `interest_period_to` | string | Период шага начисления |
| `interest_calculated_amount` | integer | Расчётная сумма шага в копейках |
| `store_id` | string | nullable; только `expense` — точка чека (`stores`). Форма его не отправляет |
| `store_name` | string | nullable; имя из `stores` (обогащение в SELECT) |
| `receipt_import_id` | string | nullable; если операция создана из чека — для иконки и попапа деталей |
| `shop_id`, `shop_name`, `shop_icon` | | Магазин (`shops`); иконка из каталога категорий |
| `tags` | array `{id,name}` | Теги операции (`transaction_tags` + `tags`); не колонка БД |

`transfer_is_out` вычисляется в sqlc-запросах (`CASE` + подзапрос по `transfer_group_id`), не хранится в таблице `transactions`.

### Иконка чека в списке

Если `receipt_import_id` задан — рядом с суммой кнопка «Данные чека» (`ReceiptDetailDialog`): все позиции чека, ссылка на `check_url`. Подсветка строки (`highlight_item_index`) есть только если у операции задан `receipt_item_index` (старый import по позициям). Новый import и attach подсвечивают чек целиком. См. [receipt-scanner.md](receipt-scanner.md).

В ответах **дашборда** и **сводки счетов** (`WalletBalance` / `GET /dashboard`, `/wallets/summary`, `/wallets/{id}/balance`):

| Поле | Описание |
|------|----------|
| `type` | `cash` \| `bank` \| `credit_card` \| `deposit` |
| `deposit` | object | Профиль накопления: цель, прогресс, ставка. На главной виджет целей читает это поле |
| `bank_icon` | Slug логотипа банка (для `WalletIcon` на главной) |
| `forecast_balance` | Текущий баланс + `kind=future` за месяц + ещё не исполненные активные [подписки](subscriptions.md) и периодические операции (`next_run_at` в текущем месяце, TZ пользователя) + неоплаченные `scheduled`-платежи активных [кредитов](ui-credits.md) (`payment_date` в текущем месяце, счёт `debit_wallet_id`) |
| `has_future_this_month` | Есть вклад в прогноз (future-операции и/или подписки/периодические и/или кредиты) |
| `has_planned_this_month` | Вклад от `kind=future` и/или периодических и/или неоплаченных кредитов месяца |
| `has_subscriptions_this_month` | Вклад от активных подписок |

UI показывает строку прогноза, если `forecast_balance !== balance`. Подпись зависит от флагов:

| Флаги | Подпись |
|-------|---------|
| только planned | «С учётом плановых» |
| только subscriptions | «С учётом подписок» |
| оба | «С учётом плановых и подписок» |

На **веб**-главной в карточке «Общий баланс», если `total_forecast === total_balance` (нет вклада в прогноз), под суммой показывается текст «Нет ближайших подписок и периодических» (`dashboard.noUpcomingSubscriptionsOrRecurring`). На Android — без этого empty-state.

Хелпер: `$lib/forecast-label.ts` (`forecastWithLabelKey`, `aggregateForecastLabelFlags`).

## Модуль `$lib/transaction-display.ts`

| Функция | Назначение |
|---------|------------|
| `transferOutLeg(tx, siblings)` | Исходящая нога пары (min `created_at` в группе) |
| `dedupeTransferLegs(txs)` | Оставить одну строку на перевод; скрыть ногу комиссии (`expense` с `transfer_group_id`) |
| `transferRoute(tx, siblings)` | `{ from, to }` — имена счетов **в направлении движения денег** |
| `transferWalletIds(tx, siblings?)` | `{ fromWalletId, toWalletId }` для формы редактирования перевода (одна видимая нога + `transfer_is_out`) |
| `transferCommissionDisplay(tx, siblings?)` | Текст комиссии для строки перевода (`commission_display` или fallback) |
| `isTransferCommission(tx)` | `expense` с `transfer_group_id` — нога комиссии |
| `canEditTransaction(tx)` | `false` при `credit_payment_linked` или ноге комиссии — скрыть «Изменить» |
| `canRepeatTransaction(tx)` | `false` при `credit_payment_linked` или системной категории (доход/расход); переводы — без ограничения по категории |
| «Сделать платежом по кредиту» | Расход без `credit_payment_linked` / `subscription_id` / перевода → `/credits?attach_tx=` (web и Android) |
| `canDeleteTransaction(tx)` | `false` при ноге комиссии или `deletable === false` |
| `canLinkToSubscription(tx)` | Расход без `subscription_id` и без `credit_payment_linked` — пункты «Сделать подпиской» / «Прикрепить к подписке» |
| `formatTransactionWallet(tx, siblings, mode)` | Текст колонки «Счёт» |
| `transactionAmountSign(tx, opts?)` | Префикс суммы: `+`, `−` или пусто |

## Колонка «Счёт» в таблицах

Режим `mode: 'prefix'` (главная, `/transactions`, `/wallets/[id]`):

| Тип | Пример |
|-----|--------|
| Перевод | `WB → Наличка` (всегда откуда → куда, даже на странице счёта-получателя) |
| Расход | `с Кошелёк` |
| Доход | `на Зарплатная карта` |

Для перевода при **одной ноге** в списке (фильтр `wallet_id`) направление берётся из `transfer_is_out`, а не из локального `min(created_at)` среди видимых строк.

Для счетов со статусом `archived` или `deleted` компонент `TransactionWalletCell` добавляет суффикс «(архив)» / «(удалён)» по полям `wallet_status` и `transfer_wallet_status`.

## Префикс суммы

| Контекст | income | expense | transfer |
|----------|--------|---------|----------|
| Главная, `/transactions` | `+` | `−` | *(пусто)* |
| `/wallets/[id]` (`singleWallet: true`) | `+` | `−` | `−` исходящая / `+` входящая (`transfer_is_out`) |

Символ `↔` у переводов **не используется**.

## Дедупликация переводов в списках

`GET /transactions` без фильтра `wallet_id` отдаёт **одну** строку на перевод (исходящая нога). `meta.total` — число операций в журнале: перевод считается один раз, нога комиссии (`expense` с `transfer_group_id`) не считается. В БД по-прежнему две ноги перевода и отдельная строка комиссии.

`dedupeTransferLegs` на главной и в `/transactions` прячет входящую ногу и комиссию, если они всё же попали в страницу (кеш Android, старый ответ).

На `/wallets/[id]` API отдаёт ногу выбранного счёта (входящую или исходящую) — для этого счёта перевод тоже одна операция. `transferRoute` опирается на `transfer_is_out`.

## Комиссия перевода (v1.1 / v1.4.1)

В форме перевода (`TransferForm.svelte`) — опциональное поле **комиссии**. При сохранении:

- Создаётся расход на счёте-источнике в системной категории «Комиссия» (нога группы с тем же `transfer_group_id`)
- В списках и `GET /transactions/{id}` нога комиссии **не отдаётся** как отдельная операция
- На ногах `type=transfer` — поля `commission`, `commission_display`
- UI: комиссия показывается **в строке перевода** (под суммой), не отдельной строкой
- Редактирование/удаление комиссии отдельно запрещены (`ERR_COMMISSION_LINKED`); менять — через `PUT /transfers/{group_id}`, удалять — вместе с переводом (`DELETE /transfers/{group_id}` или `DELETE` ноги перевода)

OpenAPI: `CreateTransferRequest.commission`, схемы `Transfer` и `Transaction`.

## Колонка «Дата» в таблицах операций

**(v1.2.4)** Дата операции — `formatAPIOperationDateTimeForDisplay` (`$lib/dates.ts`): **`дд.мм.гггг чч:мм`** без секунд, в часовом поясе пользователя. То же правило — долги, кредиты (график, `next_run_at`), уведомления (`{date}`, `{requested_at}`). С секундами — админка (диагностика, бекапы). См. [date-time-display.md](date-time-display.md).

## Главная (`/`)

- **Сводка (v1.2.4):** на десктопе (`sm:` и шире) **«Общий баланс»** и **«Долги»** — в одной строке (`grid sm:grid-cols-2`); на мобильных — два блока столбцом.
- **Счета на главной:** спойлеры `WalletGroupPanel` — **«Мои средства»**, **«Кредитные средства»** и **«Накопления»**; на мобильных свёрнуты по умолчанию, на десктопе развёрнуты. **На `/wallets`** — те же блоки с заголовками `h2`, **без спойлеров**. В «Мои средства»: сначала `cash`, затем `bank`; внутри типа основной (`is_primary`) первым. Кредитную карту и `deposit` нельзя сделать основными. Карточки: `WalletIcon`, имя, баланс, лимит кредитки, автопополнение (`bank`), прогноз; меню «⋯» — [ui-row-actions.md](ui-row-actions.md). Группировка — `groupWalletsByType` ([ui-credit-cards.md](ui-credit-cards.md), [deposit.md](deposit.md)).
- В шапке — три кнопки **Доход / Расход / Перевод** (`NewTransactionButtons`); тип новой операции задаётся кнопкой, без переключателя в форме.
- «Последние операции» — спойлер `CollapsibleSection` (свёрнут по умолчанию на всех экранах; в `summary` — общее число операций). Внутри карточка с двумя группами в спойлерах `<details>`:
  - **Плановые** (`kind=future`) — **выше** прошлых, спойлер **свёрнут** по умолчанию, сортировка по дате убыванию (от новых к старым), до 10 записей;
  - **Прошлые** (`kind=manual`) — спойлер **открыт** по умолчанию, сортировка по дате убыванию, до 10 записей (`GET /transactions`, `limit=10`).
- **Android (офлайн):** после merge outbox + кэш список снова сортируется `date_desc` (`mergeTransactionLists` / `sortTransactionsDateDesc`) — pending из очереди не должны подниматься в порядке FIFO (от старых к новым).
- Внизу карточки — кнопка «Все операции» → `/transactions`.
- В заголовке каждого спойлера — число операций в группе (`meta.total`): перевод — одна операция, комиссия в счётчик не входит. То же число на веб и Android.
- Колонки: дата, счёт, категория (с `CategoryIcon`), сумма, описание; меню «⋯» в каждой строке (как на `/transactions`).

## Все операции (`/transactions`)

- Две группы в спойлерах `<details>` внутри одной карточки (как на главной), если фильтр **«Вид»** (`kind`) не задан:
  - **Плановые** (`kind=future`) — **выше** прошлых, спойлер **свёрнут** по умолчанию, сортировка `date_desc`, до 20 записей первой страницы (без пагинации);
  - **Прошлые операции** (`kind=manual`) — спойлер **открыт** по умолчанию, сортировка `date_desc`, пагинация **20** на страницу (`?page=`, `TransactionPagination` только под блоком прошлых).
- При фильтре `kind=manual` или `kind=future` — один плоский список с пагинацией (как раньше).
- Общие фильтры (даты, тип, счёт, категория, магазин, тег, поиск) применяются к обеим группам; `TransactionContextStats` учитывает `kind`, если он задан; без `kind` — `include_future=true` (доход/расход по плановым и фактическим). Число **«Операций»** в сводке — сумма `meta.total` групп (как в заголовках спойлеров): перевод один раз, комиссия не отдельно. Это не `transaction_count` из stats API (тот считает только доход/расход).
- Заголовок страницы — «Все операции» (`transactions.all`); пункт верхнего меню — «Операции» (`nav.transactions`).
- В списке (`TransactionList` — главная, все операции, счёт, статистика, должник, входящие): **магазин** и **теги** — в колонке описания/комментария рядом с `description` (`TransactionMerchantTags`: иконка + имя, chips тегов). Категория отдельно, без магазина/тегов. Длинное имя магазина и длинный комментарий обрезаются многоточием в одну строку (полное значение — в подсказке `title`) и не раздвигают остальные колонки и меню «⋯». Теги и ссылка из описания, если не помещаются рядом, переносятся на следующую строку.

## Операции счёта (`/wallets/[id]`)

- Список — плоский, с пагинацией (20 на страницу); без фильтра `kind` в списке **и** плановые, и фактические операции.
- `TransactionContextStats`: без `kind` — `include_future=true`; число **«Операций»** — `meta.total` списка (`txTotal`), как на `/transactions`, а не `transaction_count` из stats API.

## Создание операций

Компонент `$lib/components/NewTransactionButtons.svelte` — три `IconButton` в шапке:

| Экран | Кнопки |
|-------|--------|
| `/` (главная) | Доход, Расход, Перевод |
| `/transactions` | Доход, Расход, Перевод |
| `/wallets/[id]` | **≥ md:** Доход, Расход, Перевод (рядом с меню «⋯» счёта), в том числе у накопления `deposit`. Чек на `deposit` скрыт. **&lt; md:** операции в меню «⋯» |

Иконки — Font Awesome Solid (`f067` доход, `f068` расход, `f0ec` перевод); видимый текст только в `title` / `aria-label`.

`TransactionForm` при **создании**: без вкладок типа; заголовок модалки — «Доход» или «Расход» (`defaultType` из родителя). При **редактировании** — заголовок «Изменить операцию», тип текстом, смена типа запрещена API. Порядок полей: счёт → категория → подкатегория → сумма → дата → спойлер **«Время, комментарий, магазин, теги»** (`transactions.field.optionalDetails`: время → описание / `description` → магазин → теги). Между категорией и подкатегорией селекта точки нет; магазин один — combobox в спойлере. Форма не отправляет `store_id`. Дата — `DateTimePicker` с `timeMode: optional` и `showOptionalTimeUI={false}` (время в спойлере; если не меняли — текущее / из БД). Спойлер свёрнут по умолчанию; при редактировании/повторе открыт, если заполнены комментарий, магазин или теги. Подкатегория и магазин — единый `Combobox` с `allowCreate`: ввод фильтрует список; точное совпадение выбирает существующее (у магазина — также по алиасам, подпись и выбранное значение остаются основным именем, пункт «Создать» при точном совпадении не предлагается); иначе — создание по имени (`subcategory_name` / `shop_name`, пункт «Создать «…»»). Теги — chips + ввод с подсказками по тексту (`tag_ids` / `tag_names`). Справочники: `/shops` и `/tags` (отдельные страницы; поиск по названию в списке). У магазина — основное имя, алиасы и действие «Объединить» (остаётся выбранный магазин), иконка из каталога категорий (`CategoryIconPicker`). В журнале и в фильтрах алиас не является отдельным магазином.

**Платёж по кредиту из формы:** при выборе системной «Кредиты» (создание расхода) вместо подкатегории — список активных кредитов; спойлер опциональных полей **не показывается** (магазин, теги, описание скрыты); поле времени вынесено сразу под датой, без `<details>`. Описание платежа задаёт сервер (имя кредита). См. [credit-payment-link.md](../roadmap/credit-payment-link.md).

`TransferForm` — отдельная модалка по кнопке перевода на тех же экранах. **(v1.2.3)** В селектах «Откуда» и «Куда» выбранный в одном поле счёт **не показывается** в другом (`transferWalletOptions` в `$lib/transfer-wallets.ts`); при совпадении значений (например, один активный счёт) поле «Куда» сбрасывается на другой счёт. При создании перевода со **страницы счёта** (`/wallets/[id]`) в «Откуда» подставляется **текущий счёт** (как счёт в `TransactionForm` для дохода/расхода); на главной и в «Все операции» — **основной** счёт (`defaultWalletId` без явного id).

## Редактирование дохода и расхода

Из списка операций (`TransactionList` — главная, `/transactions`, `/wallets/[id]`) — пункт меню «Изменить» открывает `TransactionForm`:

- API: `PUT /api/v2/transactions/{id}` (`updateTransaction` в клиенте)
- Можно менять: счёт, категорию, подкатегорию, магазин, теги, сумму, описание, дату
- **Тип** (`income` / `expense`) не меняется — в форме показывается текстом; при смене типа в теле запроса — `ERR_TX_TYPE_CHANGE`
- Дата в будущем (в TZ пользователя) → `kind=future` (плановая операция)
- Операции с `credit_payment_linked` **не** открывают форму «Изменить» (`canEditTransaction`). В меню строки — **«Изменить время»**
- Меняются только час и минута `transaction_date` в часовом поясе пользователя; календарный день тот же. Сумма, счёт, категория, описание и связь с платежом не меняются
- Полный `PUT /transactions/{id}` по-прежнему отвечает `ERR_CREDIT_CANNOT_EDIT_PAYMENT`. Узкая запись — `PUT /transactions/{id}/time`
- Время автосписания кредита (`debit_time_local`) не меняется. Если запись не удалась, в строке остаётся прежнее время и показывается toast

## Редактирование перевода (v1.1)

Из списка операций (`TransactionList`, страница счёта, `/transactions`) — кнопка «Изменить» открывает `TransferForm` в режиме редактирования:

- API: `PUT /api/v2/transfers/{group_id}` (`updateTransfer` в клиенте)
- Счета «откуда/куда» — `transferWalletIds()` (корректно при одной ноге на `/wallets/[id]`)
- Операции с `credit_payment_linked` **не** редактируются из списка (`canEditTransaction`)

## Фильтры

`TransactionFilters` внутри `FilterPanel`: на мобильных — спойлер «Фильтры» с chevron; на десктопе — всегда открыта. Поля с `dateOnlyPicker`: только дата, границы суток — `fromDateLocalStart` / `toDateLocalEnd` (`$lib/dates.ts`) в часовом поясе пользователя. Дополнительно: `shop_id`, `tag_id` (списки из справочников). Фильтра «Точка из чека» нет. См. [date-time-display.md](date-time-display.md). Используется на `/transactions` и странице счёта. На `/stats` свой набор фильтров; магазин там тоже из каталога (`shop_id`).

Подробнее: [ui-row-actions.md](ui-row-actions.md).

## Иконки в выпадающих списках

`Select` и `Combobox` поддерживают опциональное поле `icon` в элементах списка (`$lib/select-options.ts`, `SelectOptionIcon.svelte`):

| Тип | Отображение |
|-----|-------------|
| Счёт | `WalletIcon` (`cash` / `bank` / `credit_card` / `deposit`; у `deposit` без банка — иконка наличных, с банком — логотип) |
| Банк | логотип из `icon_path` |
| Категория / подкатегория | `CategoryIcon` по slug |

Хелперы: `walletSelectOptions`, `bankSelectOptions`, `categorySelectOptions`, `subcategorySelectOptions`. В селектах счетов порядок как на главной / `/wallets`: `cash` → `bank` (внутри типа основной первым), затем кредитные карты и накопления (`sortWalletsForSelect` → `groupWalletsByType`). Используется в формах операций, переводов, долгов, кредитов, бюджета, фильтрах, импорте, периодических операциях.

## Пагинация

Общий компонент — [ui-pagination.md](ui-pagination.md). На `/transactions` (режим с `kind`-фильтром или блок «Прошлые операции» в раздельном режиме) и в операциях счёта: **20** записей на страницу (`limit=20`), номер страницы в URL (`?page=`). Кнопки «В начало», «Назад», «Вперёд», «В конец» всегда на месте; на первой/последней странице недоступные — `disabled`. Блок скрыт, если страница одна.

## Действия в списке операций

`TransactionList` — меню «⋯» в каждой строке (повторить, сохранить как шаблон, сделать периодической, изменить, удалить). На мобильных меню в шапке карточки рядом с суммой. Используется на **главной** («Последние операции»), `/transactions`, странице счёта. После create/edit/delete — silent reload (`loadAll` / `load` / `onsaved`), не только filter списка: иначе балансы (и вторая нога перевода) не обновляются (см. [ui-stable-layout.md](ui-stable-layout.md)). Android: `afterOnlineWrite` в offline wrappers + `dataRefreshTick` в `finish` форм.

На странице **удалённого** счёта (`/wallets/[id]`, `status = deleted`) в меню операций доступно только **«Повторить»** — см. [wallets-archive-delete.md](wallets-archive-delete.md).

**Повторить (v1.2.3)** — открывает форму **создания** новой операции с полями из выбранной строки (счёт, категория, сумма, описание; для перевода — счета, сумма, комиссия); дата — текущая. Работает для **дохода**, **расхода** и **перевода**. Доход/расход — `TransactionForm` (`repeatFrom`); перевод — `TransferForm` (`repeatFrom`). Недоступно для операций с `credit_payment_linked` и для дохода/расхода в **системных категориях** (как «Сделать периодической»).

**Шаблоны операций (v1.5.0)** — именованные пресеты полей для быстрого ручного создания (не scheduler). Управление: `/transaction-templates` (web — «Прочее»; Android — левое меню; в меню строки — «Создать операцию»). На главной — спойлер «Шаблоны» (`CollapsibleSection`, **свёрнут по умолчанию**) в едином стиле с группами счетов / «Последние операции», **перед** спойлером бюджета (скрыт, если шаблонов нет); тап по шаблону → форма с prefill (`repeatFrom` / `?template=`). Из журнала — «Сохранить как шаблон» (те же ограничения, что у «Повторить»). API: `/api/v2/transaction-templates`. План: [transaction-templates.md](../roadmap/transaction-templates.md).

## Категории с одинаковым именем

`$lib/category-label.ts`: `categorySelectLabel` / `duplicateCategoryNames` — суффиксы «(Доход)» / «(Расход)» в фильтрах и статистике, когда имя совпадает (например системные «Долги»).

## Формат денег

`web/src/lib/money.ts`: отображение и ввод с разделителем тысяч **пробелом** (`10 000.00`).

**Отображение сумм в UI:** компонент `MoneyDisplay.svelte` (`web/src/lib/components/MoneyDisplay.svelte`) — единая точка для read-only сумм. Принимает `value` (строка `_display` из API), `cents` (копейки) и опционально `currency` (добавляет символ валюты, например `₽`). Логика форматирования — в `$lib/money-display.ts` (`formatMoneyForDisplay`); для интерполяции в i18n (`tr(..., { values: { amount } })`) используйте ту же функцию.

В журнале, карточках и формах `MoneyDisplay` получает **валюту строки** (`tx.currency` / `wallet.currency`), не профиль. Символ — из каталога `GET /currencies` (`formatBalance`). Сводки не смешивают валюты: главная — `totals_by_currency[]`; `/stats` и `/budget` — переключатель при нескольких валютах. Подробно: [multicurrency.md](../roadmap/multicurrency.md).

**Ввод:** компонент `MoneyInput.svelte` — при вводе курсор сохраняется при форматировании (`mapMoneyInputCursor`).

**Поля ввода суммы (v1.2.3):** пустое значение и ноль не показываются как `0.00` — поле остаётся пустым, подсказка `placeholder="0.00"`. При потере фокуса нулевой ввод очищается (`formatMoneyInput`). Для подстановки значений из API в формы используйте `formatMoneyForInput`, не `formatMoneyDisplay`.

**Калькулятор +/− в поле суммы:** можно ввести выражение вроде `7899+500` или `100+200-50` (разделители тысяч и десятичная точка/запятая допустимы). При blur и при сохранении (`toCents` / `toAPIAmount`) выражение считается в копейках и подставляется результат (`8 399.00`). Во время ввода операторы сохраняются (`formatMoneyLive`). Неполное выражение (`7899+`) результат не подставляет. То же в Android UI (`android/ui` — тот же `money.ts`).

## Тесты

- `TestTransferRollbackOnError` — атомарность перевода при сбое второй ноги.
- `money.test.ts` — стабильность курсора в `MoneyInput`, `formatMoneyForInput` / `formatMoneyInput` (ноль → пусто), выражения `+/−`.
- `money-display.test.ts` — `formatMoneyForDisplay` (разделитель тысяч, валюта).
- `wallets.test.ts` — `defaultWalletId` (контекстный счёт vs основной).
- `select-options.test.ts` — иконки и подписи опций селектов.
- `e2e/money-input.spec.ts` — пустые поля суммы и placeholder в формах счёта, операций, перевода, периодических операций.
- `e2e/transaction-filters.spec.ts` — фильтры и пагинация на `/transactions` (20 на страницу).
- `e2e/transaction-actions.spec.ts` — спойлеры плановых/прошлых на `/transactions` и главной.
- `e2e/credit-payment-time.spec.ts` — меню платежа кредита без пунктов подписки; после «Изменить время» в строке новое время и та же дата.
- `transaction-display.test.ts` — `canRepeatTransaction` (ограничения как у редактирования).

## Требование для новых экранов

При добавлении таблицы операций:

1. Использовать `formatTransactionWallet` и `transactionAmountSign` вместо дублирования логики.
2. Для списка одного счёта передавать `{ singleWallet: true }` в `transactionAmountSign`.
3. Передавать полный массив `siblings` в хелперы маршрута (для случая двух ног в одном ответе).
4. На общих списках применять `dedupeTransferLegs` перед `{#each}`.
5. Суммы в разметке — через `MoneyDisplay`; в строках i18n — `formatMoneyForDisplay` из `$lib/money-display.ts`.
6. Соблюдать порядок колонок — [ui-table-columns.md](ui-table-columns.md) (дата → счёт → … → сумма).

## Общий компонент списка

`TransactionList` — единая таблица строк операций на **главной** («Последние операции»), `/transactions`, странице счёта, `/stats` (поиск), `/debtors/[id]` («Последние операции»).

- `$lib/components/TransactionList.svelte` — разметка desktop-таблицы и mobile-карточек;
- `$lib/components/TransactionCategoryCell.svelte` — колонка «Категория»: `иконка Категория → иконка Подкатегория` (если есть подкатегория); иконка подкатегории — `subcategory_icon` из API, fallback — `category_icon`;
- входные данные: `transactions`, `siblings`, `showCategory` (на странице должника — `false`), `showAmountSign`, скрытие/показ колонки описания и действий;
- логика отображения — `$lib/transaction-display.ts` (`dedupeTransferLegs`, `formatTransactionWallet`, `transactionAmountSign`, `canDeleteTransaction`).

### Страница должника

Блок «Последние операции» (`debts.recentTransactions`): спойлер `CollapsibleSection` (свёрнут по умолчанию); без колонки «Категория», с префиксом `+/−` у суммы. В меню «⋯» — только **Удалить** (где API вернул `deletable: true`). Начальную операцию долга нельзя удалить при наличии погашений — пункт скрыт; при прямом DELETE — `409` / `ERR_LINKED_TX_DELETE`. См. [ui-dialogs.md](ui-dialogs.md).

Статус: реализовано в `$lib/components/TransactionList.svelte`.

## Связанные документы

| Документ | Содержание |
|----------|------------|
| [date-time-display.md](date-time-display.md) | Форматы даты/времени, DateTimePicker |
| [ui-table-columns.md](ui-table-columns.md) | Порядок колонок (дата → счёт → … → сумма) |
| [ui-navigation.md](ui-navigation.md) | `BackLink` на `/transactions` → главная; кликабельные счета |
| [data-model.md](data-model.md) | `transfer_group_id`, вычисляемые поля в sqlc |
| [api/openapi.yaml](api/openapi.yaml) | Схемы `Transaction`, `Dashboard`, `WalletBalanceSummary`, `StatsSummary`, `/stats/*`, `ErrorResponse.error.field` |
| [ui-row-actions.md](ui-row-actions.md) | `RowActionsMenu`, `FilterPanel` |
| [ui-navigation.md](ui-navigation.md) | Фильтры и пагинация списков — те же хелперы отображения строк |
| [ui-stats.md](ui-stats.md) | Страница `/stats` |
