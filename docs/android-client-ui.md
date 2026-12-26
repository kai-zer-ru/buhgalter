# Android-клиент — UI

Интерфейс приложения: отдельный SvelteKit-проект в `android/ui/`, не общий с веб-версией.

## Оболочка

Файлы: `android/ui/src/lib/android/`.

- **AndroidShell.svelte** — фиксированная оболочка на весь экран: шапка, скроллируемый `main`, полоска соединения внизу
- **Боковое меню (drawer)** — выезжает **слева**, ширина ~70% экрана (65–75%)
- **OfflineSyncBanner** — полоска статуса очереди офлайн-операций под шапкой
- **ConnectionStatusBar** — «Нет соединения» закреплена внизу; контент не заходит под неё

Веб-версия (`web/`) эту оболочку не использует.

## Кнопка «Назад» (Android)

`back-handler.ts` + `@capacitor/app`: drawer → модалки / confirm → `history.back()` → на корне (`/`) двойное нажатие с подтверждением → выход. Внешняя ссылка (`pendingDeepLink`: пуш, share, ярлык, виджет) не затирает текущую запись: тот же path и query пропускается (`deepLinkHistoryAction`), иначе переход пушится без `replaceState`. Холодный старт уже открыт на `/`, поэтому системный «Назад» с единственной внешней страницы открывает главную. Форма поверх списка по-прежнему снимается одним «Назад»; чужой корень без истории по-прежнему сразу закрывает приложение.

## Формы операций и переводов

Полноэкранные маршруты вместо `ModalShell`:

| Маршрут | Назначение |
|---------|------------|
| `/transactions/new?type=expense\|income` | Новая операция |
| `/transactions/[id]/edit` | Редактирование |
| `/transfers/new` | Перевод |
| `/transfers/[groupId]/edit` | Редактирование перевода |
| `/debts/new?direction=lent\|borrowed` | Дать в долг / взять в долг |
| `/debts/[id]/settle` | Погашение долга |
| `/wallets/[id]/charge-fee` | Комиссия по кредитной карте |
| `/wallets/[id]/change-limit` | Изменить кредитный лимит (только онлайн) |
| `/wallets/[id]/auto-topup` | Автопополнение счёта |
| `/credits/[id]/pay` | Платёж по кредиту |
| `/credits/[id]/complete` | Досрочное закрытие |
| `/credits/[id]/change-wallet` | Смена счёта списания |
| `/credits/[id]/debit-time` | Время автосписания |
| `/credits/[id]/change-name` | Переименование |
| `/credits/[id]/change-bank` | Смена банка |
| `/subscriptions/new` | Новая подписка (`?from_tx=` — префилл из операции) |
| `/subscriptions/[id]/edit` | Редактирование подписки |

Шапка формы — через `shell-header.ts` в `AndroidShell`.

Формы долгов «дать в долг» / «взять в долг» — полноэкранные маршруты (`FormPageShell`), кнопки на списке — в одну строку (`.btn-pair-row`).

### Сохранение и возврат

| Контекст | После «Сохранить» |
|----------|-------------------|
| **Настройки** (`/settings/*`) | Toast, остаётесь на том же разделе |
| **Админка** (`/admin/*`) | Toast, остаётесь на том же разделе |
| **Формы «Добавить» и «Редактировать»** (операция, перевод, долг, счёт; действия по кредиту и т.п.) | `leaveForm(returnTo)` (`form-nav.ts`): **`history.back()`**, чтобы снять слот формы. Не `gotoReplace(returnTo)` после push — иначе в стеке два одинаковых `returnTo` и первое «Назад» выглядит как no-op |
| **Мастер кредита** (`/credits/new/*`) | Шаги и финал — `gotoReplace` (один слот мастера) |
| **Отмена / «Назад» в шапке** (`FormPageShell`) | `onback` или `leaveForm(backHref)` / `history.back()` |

Ссылки на формы передают `from` (напр. «Новый счёт» с `/wallets` → `/wallets/new?from=%2Fwallets`).

Хелперы URL — `$lib/android/form-routes.ts` (`AppHref`); динамический `goto`/`resolve` — `resolveAppPath` / `gotoReplace` / `leaveForm` в `form-nav.ts`. Не оборачивать произвольный `string` в typed `resolve` — см. [ui-sveltekit-checks.md](ui-sveltekit-checks.md).

Исключение: **отключение сервера** (Настройки → Сервер) — переход на `/server-setup`, не обычное сохранение.

### Баланс счёта после мутаций

На карточке счёта (`/wallets/[id]`) после сохранения операции `dataRefreshTick` перезагружает **счёт + баланс + список** (не только операции). Успешный `POST`/`PUT`/`PATCH`/`DELETE` в Android `client.ts` вызывает `clearRefCache({ preserveAuthMe: true })` + `invalidateApiCache`: снимки разделов **остаются** (офлайн-карточки должника/счёта/кредита не пропадают), следующий онлайн-GET идёт в сеть. Если `/wallets` пуст — seed из `ui/meta`. Онлайн-write во всех offline wrappers → `afterOnlineWrite` (`dataRefreshTick`); без этого delete/save на списке (без remount формы) оставлял stale UI до sync.

### Селект счетов в формах

В списках счетов форм (`walletSelectOptions`, `transferWalletOptions`) порядок как на главной и `/wallets`: `cash` → `bank` (внутри типа основной первым), затем кредитные карты и накопления `deposit`. Хелпер `sortWalletsForSelect` — через `groupWalletsByType`.flat(). Кредитную карту и `deposit` нельзя сделать основными (`canSetAsPrimary`).

На главной и `/wallets` блоки — `groupWalletsByType`: «Мои средства» (`cash`, затем `bank`, внутри типа основной первым), «Кредитные средства», «Накопления».

### Создание кредита (пошаговый мастер)

Полноэкранные шаги (`FormPageShell`, draft в `$lib/credits/create-draft.ts`):

| Шаг | Маршрут | Содержание |
|-----|---------|------------|
| Основное | `/credits/new/basics` | тип, имя, сумма / ипотека, дата, срок, ставка, интервал |
| Параметры | `/credits/new/options` | счёт, сумма платежа, первый платёж сегодня, ретроучёт, банк, автосписание / время |
| График | `/credits/new/schedule` | preview / ручные строки, ретро-списания → `POST /credits` |

Вход: `/credits` → «Новый кредит» → `/credits/new?from=…` (редирект на `basics` через `gotoReplace`). Переходы между шагами и отмена — тоже `replaceState`, чтобы в истории оставался **один** слот мастера; «Назад» в шапке формы листает шаги через `prevCreditCreateStep`. После сохранения — карточка кредита с `replaceState` (назад → список, без мастера).

### Только веб-версия

В мобильном клиенте **нет**:

- **Управления пользователями** (`/admin/users`) — создание, модерация, сброс пароля, блокировка; в APK доступны системные настройки, бэкапы и диагностика.

Офлайн outbox / SWR ref-cache — только Android; в веб не переносится.

## Навигация (drawer)

Прямые ссылки в боковом меню (без drill-down подменю); **«Главная»** — первый пункт. **Настройки** и **Админка** ведут на хаб-страницы со списком разделов (`SectionNavHub.svelte`).

| Раздел | Маршруты |
|--------|----------|
| Главная | `/` |
| Счета | `/wallets`, `/wallets/new`, `/wallets/[id]` — редактирование: поле «Начальный баланс» из `initial_balance`, не `balance_display` ([data-model.md](data-model.md)). На `/wallets/[id]` поля правки стоят сеткой: с `sm` по два в ряд, на широком экране по три. Подписи — `.field-label`, поля одного ряда на одной высоте. У кредитки лимит в форме правки — `MoneyInput` только для чтения. У накопления `deposit` те же кнопки дохода, расхода и перевода, что у остальных счетов |
| Операции | `/transactions`, `/transactions/new`, `/transactions/[id]/edit`, `/transfers/new`, `/transfers/[groupId]/edit` |
| Долги | `/debts`, `/debts/[id]/settle`, `/debtors/[id]` |
| Кредиты | `/credits`, `/credits/new/*` (мастер), `/credits/[id]` и подмаршруты действий. Деталь кредита в SWR (`GET /credits/{id}`); слушает **path-aware** `refCacheUpdate` (+ `dataRefreshTick`), **не** `refCacheTick` — иначе без `assignIfChanged` залипал «Обновляем данные…». Фоновый soft-refresh через `assignIfChanged`. После оплаты список активных не подменяется одним кредитом (`onCreditUpdated` патчит только уже лежащий GET) |
| Подписки | `/subscriptions`, `/subscriptions/new`, `/subscriptions/[id]/edit`, `/subscriptions/[id]/find-transactions` (find/attach — online-only); create/update через offline outbox |
| Периодические операции | `/recurring-operations` (`?from_tx=` — префилл); крошки `Главная → Периодические операции` |
| Категории | `/categories` (`?type=income` — фильтр); крошки `Главная → Категории` |
| Бюджет | `/budget` |
| Статистика | `/stats` |
| Настройки | `/settings` — хаб с переходами в разделы |
| Админка | `/admin` — хаб (только для `is_admin`) |
| Выход | очистка токена → `/login` |

Формы операций, переводов, долгов, счетов, подписок, создания кредита и действий по кредиту — полноэкранные маршруты (`FormPageShell`). Нижние кнопки (`footer`) всегда прилипают к низу viewport: скроллится только середина формы (`form-page-scroll`), а `android-shell-main` в режиме формы (`android-shell-main-flush`) не прокручивается. На экране чека эта полоса есть только на подтверждении import и attach; кнопки там — те же две колонки, что у создания операции. На import подпись «Сохранить», без числа операций. «Общая категория» на подтверждении свёрнута в спойлер. Шаг сканирования полосы не показывает, «Сканировать QR» и «Загрузить фото» стоят по центру. Подробно: [android-client-receipts.md](android-client-receipts.md#кнопки).

Остаются попапами: `UpdateAvailableModal`, `ConfirmDialog`, показ созданного API-токена, `CategoryIconPicker`, `SubcategoryFormDialog` (создание/правка подкатегории на `/categories`), окно категории позиции чека (`ReceiptItemCategoryButton`).

Скроллбары в UI скрыты (контент прокручивается, полоса не занимает ширину).

### Настройки (`/settings`)

Хаб-страница (`SectionNavHub`) со списком разделов и chevron. Крошки: на хабе `Главная → Настройки`; на подстранице `Главная → Настройки (ссылка) → Раздел`. Профиль перенесён с `/settings` на `/settings/profile`.

| Раздел | Маршрут |
|--------|---------|
| Профиль | `/settings/profile` — тема: **Как на устройстве** (`system`, по умолчанию), светлая, тёмная; `system` резолвится через `prefers-color-scheme`. Тема, стиль интерфейса и остальные поля применяются только по «Сохранить» (как в вебе); сохранение — только онлайн. Кнопка **«Удалить данные»** (только онлайн) сбрасывает учёт к состоянию нового пользователя |
| Пароль | `/settings/password` |
| Безопасность | `/settings/security` |
| Сервер | `/settings/server` |
| API-токены | `/settings/tokens` |
| Семья / команда | `/settings/family` (флаг `family`); `kind` family/team; accept `/settings/family/accept?code=`; scheme `ru.kai_zer.buhgalter://invite/{code}` → `/invite/{code}` → accept. QR: камера и файл, `parseInviteQr`. Чужой host — предупреждение и блок, только если задан внешний URL профиля и host не LAN и не он; без внешнего URL код принимается на текущем сервере. Online-only. После смены membership, share и unshare — `resetCachesAfterMembershipChange` (ref-cache, ledger, виджеты). Счета: бейдж «Семья», share/unshare, тумблер семейного счёта; личные «Мои средства» и «Кредитные» под одним заголовком. Главная/статистика/бюджет — сегмент Всё/Личное/Семья (или Команда); виджеты `scope=all`. См. [household.md](household.md) |
| Банковские уведомления | `/settings/bank-notifications` (push банков и кошельков + SMS; тумблер «Уведомления в шторке» — Accept/Reject без открытия приложения; черновики — `/settings/bank-notifications/drafts`; уникальная пара расход+пополнение — одна карточка перевода) |
| Импорт / экспорт | `/settings/import` — Cubux (операции) и [«Бухгалтер»](import/buhgalter.md) (полный перенос учёта) |

Пункта «Уведомления» в хабе нет. Страница `/settings/notifications` по прямому адресу остаётся и показывает баннер «Настройте уведомления в веб-версии».

### Админка (`/admin`)

Хаб-страница (только для `is_admin`; иначе редирект на `/`). Системные настройки перенесены с `/admin` на `/admin/system`. Крошки — по той же схеме, что у настроек.

| Раздел | Маршрут |
|--------|---------|
| Система | `/admin/system` |
| Бэкапы | `/admin/backups`. Восстановление — фоновая задача: пока она идёт, форма недоступна, в том числе после перезапуска экрана. Статус идёт по WebSocket `/api/v2/restore/ws`, без опроса `GET /restore/jobs/{id}`. |
| Диагностика | `/admin/diagnostics` |

Управление пользователями (`/admin/users`) и переключатели модулей (`PUT /admin/features`) — только в веб-версии. Android читает `GET /features` и скрывает выключенные разделы, но не даёт их настраивать.

### Footer drawer

- **Синхронизация** — статус очереди и кнопка «Синхронизировать» (активна и офлайн: принудительный reconnect); drawer **остаётся открытым** во время sync
- **Выйти** слева, **версия APK** справа (`android/ui/package.json` → `__APP_VERSION__` при сборке)
- Клик по версии **закрывает drawer**, открывает попап «Версии» и **сразу** запрашивает `GET /version/check` (обход суточного кэша)
- Попап: версия сервера, версия приложения, ссылка «Скачать APK» (GitHub release серверной версии), предупреждение при рассинхроне версий
- Значок **!** у версии в drawer — когда версия приложения **старше** `current_version` с `GET /api/v2/version/check` (`app < server`)
- При офлайне в попапе версия сервера «Недоступно», ссылка на APK скрыта
- При `app < server` клиент подтягивает UI-строки с `GET /api/v2/ui/i18n/{lang}` (см. [android-client-platform.md](android-client-platform.md#локализация-android))
- **«Поделиться»** из другого приложения (текст / изображение) открывает `/transactions/new?type=expense` с префиллом описания

## Блокировка приложения

- Экран PIN (`AppLockScreen`) — после входа, до основного UI; биометрия — иконка отпечатка в нижнем левом углу цифровой клавиатуры
- Настройка: `/settings/security` — включение, смена PIN, биометрия, **таймаут** в фоне (30 с…1 час), опция **показывать виджеты при блокировке** (по умолчанию выкл.)
- По умолчанию: повторная блокировка через 1 мин в фоне
- **Выход** сбрасывает PIN и биометрию — новый вход требует настройки блокировки заново (см. [android-client-platform.md](android-client-platform.md))

## Публичные экраны (без drawer)

| Экран | Маршрут | Назначение |
|-------|---------|------------|
| Адрес сервера | `/server-setup` | Первый запуск: LAN discovery + ручной **LAN URL**. Под «Продолжить» — «Войти в демо-режим» |
| Выбор входа | `/login` | «Логин / пароль» и «API-токен», под ними «Войти в демо-режим», затем «Сменить сервер» |
| Логин / пароль | `/login/password` | `POST /auth/login` → session Bearer; назад → `/login` |
| API-токен | `/login/token` | Вставка Bearer API-токена; назад → `/login` |
| Сервер (расширенно) | `/settings/server` | Внешний URL, домашние Wi‑Fi, LAN fallback, HTTPS TOFU, отладочное логирование, экспорт outbox |

Пока URL сервера не задан, приложение удерживает пользователя на `/server-setup`.

На `/server-setup` (под «Продолжить») и на `/login` (под способами входа, выше «Сменить сервер») есть тихая текстовая кнопка «Войти в демо-режим» и строка «Публичный стенд, данные общие». Пустой профиль входит сразу. Сохранённый свой адрес заменяется только после подтверждения. Ошибка остаётся на том же экране: строка на `/server-setup`, toast на `/login`. Формы пароля и токена эту кнопку не показывают. Подробно: [android-demo-login.md](../roadmap/android-demo-login.md).

## Поиск сервера в LAN

Компонент `ServerDiscoveryPanel.svelte` на `/server-setup` и `/settings/server`.

1. Требуется **Wi‑Fi** (не мобильная сеть).
2. Параллельно: **mDNS** (`_buhgalter._tcp`, ~4 с, plugin `LanDiscovery`) и **скан /24** на порту API (8765).
3. Каждый кандидат проверяется через `GET /api/v2/health`.
4. В списке: LAN-адрес (`192.168.x.x:8765`), версия, статус БД; если сервер вернул `external_url` (внешний URL из админки) — строка «Внешний: domain» (reverse DNS по IP **не** используется).
5. Тап по строке подставляет **LAN URL** в форму (не HTTPS-домен).

Код: `lan-discovery.ts`, `mdns-discovery.ts`, `LanDiscoveryPlugin.java`.

## Главная

- Сводка по счетам (включая кредитные карты), карточка долгов, виджет бюджета месяца — как в веб-дашборде. «Итого» — строки `totals_by_currency` (валюта профиля первая). На `/wallets/new` — селектор валюты из `GET /currencies`; на `/stats` и `/budget` — чипы валюты при нескольких счетах разных валют.
- Последние операции (ручные и плановые)
- Создание дохода / расхода / перевода; из меню операции — повтор, «сделать периодической» (`/recurring-operations?from_tx=`), «сделать подпиской» / «прикрепить к подписке» (`/subscriptions/new?from_tx=` / `/subscriptions?attach_tx=`), **«прикрепить чек»** (`/receipts/attach?attach_tx=` — online-only, модуль `receipt_scanner` + токен на сервере; см. [receipt-scanner.md](receipt-scanner.md)). У платежа кредита (`credit_payment_linked`) пунктов подписки нет: **«Изменить время»** меняет только час и минуту этой операции, день и время автосписания кредита остаются
- **Import чека** — кнопка **«Чек»** → `/receipts/import` (online-only). **Attach / просмотр / открепление** — меню операции, маршруты `/receipts/attach`, `/receipts/[id]`. Подробно: [android-client-receipts.md](android-client-receipts.md), [receipt-scanner.md](receipt-scanner.md).

## Ошибка загрузки страницы

Если **первая загрузка данных** экрана не удалась, пользователь видит карточку с текстом ошибки и кнопкой **«Повторить»** — не пустой экран и не toast вместо контента.

### Компоненты и хелперы

| Файл | Назначение |
|------|------------|
| `PageLoadGate.svelte` | Обёртка: загрузка → ошибка (с retry) → слот с контентом |
| `page-load.ts` | `capturePageLoadError()`, `reportPageLoadFailure()` |
| `EmptyStateCard.svelte` | Карточка для loading/error/пустых списков (используется внутри gate) |

Ключ i18n: `common.loadFailed` — запасной текст, если нет сообщения от API. Ошибки сети, `UNREACHABLE` и офлайн cache-miss (`OfflineCacheMissError`) — всегда `common.server_unavailable` («Сервер недоступен…»), без URL и native-текста; маппинг в `formatApiError` / `toast.fromError`.

### Правила

1. **Только начальная загрузка страницы** — `PageLoadGate` / `loadError` для данных при открытии экрана или смене id. Состояния кнопок («Сохранить…», `saving`) и отправка форм — по-прежнему через toast.
2. **Пустой список ≠ ошибка** — `EmptyStateCard` с `*.empty` показывается только после успешной загрузки, когда записей нет. При сбое загрузки — `PageLoadGate` с `loadError`, а не текст «список пуст».
3. **Фоновое обновление (SWR)** — если данные уже на экране (кеш ref-cache), сбой фонового запроса даёт **toast**, экран не заменяется ошибкой (`reportPageLoadFailure({ background: true, hasData: true })`).
4. **Первая загрузка без кеша** — inline-ошибка в `PageLoadGate`, toast **не** дублируется.
5. **Шапка, крошки, фильтры** — остаются видимыми; gate оборачивает только тело списка / формы (как пустые состояния в [ui-empty-states.md](ui-empty-states.md)).
6. **Повторить** — `onretry` вызывает ту же `load()` / `loadAll()`, что и при mount.
7. **Главная** — `PageLoadGate` с «Повторить» и `common.server_unavailable` только без снимка dashboard (уже показанная сводка или `GET /api/v2/dashboard` в ref-cache). Снимок есть — сводка остаётся, офлайн показывает полоску `offline.noConnection` («Нет соединения»); неудачный refresh заглушку не ставит; списки главной не тостят `common.server_unavailable`. Успешный `getDashboard` или запись снимка прогревом снимает заглушку в том же процессе. Неготовые списки не прячут сводку и не запускают foreground-загрузку, которая её прячет. Прочие экраны без изменений: фон с уже показанными данными — toast (п. 3), первая загрузка без кеша — gate без второго toast (п. 4).

### Пример

```svelte
<script lang="ts">
	import PageLoadGate from '$lib/components/PageLoadGate.svelte';
	import { reportPageLoadFailure } from '$lib/page-load';

	let loading = $state(true);
	let loadError = $state<string | null>(null);
	let items = $state<Item[]>([]);

	async function load(opts: { background?: boolean } = {}) {
		if (!opts.background) loading = true;
		try {
			items = await fetchItems();
			loadError = null;
		} catch (err) {
			const msg = reportPageLoadFailure(err, {
				background: opts.background,
				hasData: items.length > 0
			});
			if (msg) loadError = msg;
		} finally {
			loading = false;
		}
	}
</script>

<PageLoadGate {loading} error={loadError} onretry={() => void load()} inline>
	{#if items.length === 0}
		<EmptyStateCard message={$_('items.empty')} />
	{:else}
		<!-- список -->
	{/if}
</PageLoadGate>
```

Проп `inline` — для loading текстом `<p>` (как на списках); без него — карточка «Загрузка…».

### Где применено

Все маршруты и вкладки с загрузкой данных при открытии: главная, счета, операции, кредиты, долги, бюджет, статистика, детали сущностей, полноэкранные формы (`FormPageShell`), настройки (профиль, API-токены, счета, категории, уведомления, периодические операции), админка (диагностика, бэкапы, система), `TransactionContextStats`, создание счёта.

Исключения (свои экраны ошибок, не `PageLoadGate`):

- **`+layout.svelte`** — bootstrap: нет URL → `/server-setup`; есть токен → PIN сразу (профиль из `last_user` / ref-cache / stub; probe в фоне); без токена и сервер недоступен → «Сервер недоступен» с «Повторить»
- **`/server-setup`** — inline-строка под полем (без toast-каскада)
- **Ошибки действий** (сохранить, удалить, sync outbox) — toast ([ui-toast.md](ui-toast.md))

## Поле суммы (`MoneyInput`)

Системная decimal-клавиатура на Android часто **не даёт ввести «+»**, хотя в сумме поддерживаются выражения `+/−` (`money.ts`: `100+50-20` → на blur считается итог).

Поэтому `MoneyInput` в Android UI:

- открывает **свою цифровую клавиатуру** (`MoneyKeypad`) при фокусе (`inputmode="none"`, `virtualkeyboardpolicy="manual"`, без системной soft keyboard);
- при фокусе и после возврата из другого приложения системная IME принудительно скрывается (`AppInstance.hideSoftKeyboard`);
- сетка 4×4: `1 2 3 +` / `4 5 6 −` / `7 8 9 ⌫` / `. 0 ✓✓` («Готово» на две колонки; нормализация через `formatMoneyInput`);
- клавиатура фиксируется внизу экрана (portal на `body`, `z-index: 55`);
- системная «Назад» / Escape сначала скрывают клавиатуру (`pushModalEscape`, как у модалок) — не уходят с формы;
- высота клавиатуры пишется в `--money-keypad-inset`: `FormPageShell` и `android-shell-main` поднимают контент, скролл и footer остаются доступны; выпадающие списки учитывают inset как нижнюю преграду;
- логика нажатий — `applyMoneyKeypadKey` в `money.ts` (покрыта vitest).

Код: `MoneyInput.svelte`, `MoneyKeypad.svelte`, `money-keypad-inset.ts`, `money.ts`, `suppress-system-keyboard.ts`.

## Select / Combobox / DateTimePicker

Те же компоненты, что в веб-UI: без `usePortal` список якорится через `top/bottom: 100%` на обёртку **только поля** (label и hint — снаружи `.relative`). Направление открытия выбирается **один раз** при открытии (вниз по умолчанию; вверх только если снизу не хватает места с учётом `--money-keypad-inset`) и **не меняется** при скролле/resize. Общие правила — [ui-dialogs.md](ui-dialogs.md).

## Модальные окна (`ModalShell`)

Оверлей `ModalShell` переносится в `document.body` (`use:portal`, как в web). Окно открывается у нижнего края **экрана** (на широком — по центру), где бы компонент ни стоял: внутри `TransactionList`, `PullToRefresh` или карточки. Так открывается, например, «Изменить время» у платежа по кредиту на главной, в операциях и на странице счёта.

`PullToRefresh` в покое не ставит контенту `transform` и `will-change`: они есть только пока тянут список или идёт обновление. Иначе обёртка становится containing block для `position: fixed`, и всё «фиксированное» внутри страницы прижимается к низу контента, а не экрана.

## Поле времени

Тап в любом месте `<input type="time">` открывает системный выбор времени, не только тап по иконке часов. Action `use:nativeTimePicker` (`$lib/actions/native-time-picker.ts`) на `click` вызывает `showPicker()`; у `disabled` / `readonly` поля и в старом WebView без метода поле остаётся обычным вводом. Action стоит на всех полях времени Android UI: «Изменить время», время в форме операции, время в `DateTimePicker` («Указать время» в переводе, долге, графике кредита и других формах с датой), время автосписания кредита (в карточке и в «Параметрах» нового кредита), подписки, периодические операции, уведомления, бэкапы.

## Стили и тема оформления

Общая тема и компоненты (`layout.css`, кнопки, карточки) скопированы из веб-UI на этапе выделения проекта; дальше живут только в `android/ui/`. Визуальный стиль экранов (группы с подсказкой, списки одной карточкой, бейджи, футер с действиями) — общий с вебом: [ui-visual-style.md](ui-visual-style.md).

Стили drawer: `android/ui/src/lib/android/android-shell.css`.

Кнопки, кнопка «+ Добавить» в шапке и правила про заголовки групп и подсказки — общие с вебом: [ui-visual-style.md](ui-visual-style.md) («Кнопки», «Группа»). Только в Android: кнопка «✓✓» клавиатуры суммы (`MoneyKeypad`) тоже тональная; без подсказок экраны «Черновики», «Банковские уведомления», «Сервер» и «Безопасность».

**Тема UI** (`users.theme` / `localStorage`): `light` | `dark` | `system`. Значение `system` («Как на устройстве») — default для новых пользователей и до логина; на DOM применяется resolved light/dark через `prefers-color-scheme` (слушатель `change`). То же на web. Лаунчер/splash night — отдельно, см. [android-client-platform.md](android-client-platform.md) (не зависит от настройки SPA).

## Иконка лаунчера

Генерация: цветная `android/ui/static/icon-512.png` + mono `icon-monochrome-512.png` → `make android-icons`.  
Adaptive: фон + foreground + **`<monochrome>`** (`drawable/ic_launcher_monochrome`) для Material You / тематических иконок ОС.  
Тёмный фон night (`values-night/`) и splash — системный night mode; на HyperOS/Xiaomi смена night bg home icon не гарантирована (см. [android-client-platform.md](android-client-platform.md)). SPA-тема лаунчер не меняет.

## См. также

- [android-client-platform.md](android-client-platform.md) — авторизация, офлайн, сборка
- [android/README.md](../android/README.md) — команды `make android-apk`, `make android-install`
