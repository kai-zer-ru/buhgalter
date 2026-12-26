# Roadmap

Краткая сводка по версиям. Полный список изменений — [CHANGELOG.md](CHANGELOG.md).

## Содержание

- [v1.0.0](#v100)
- [v1.1.0](#v110)
- [v1.1.1](#v111)
- [v1.2.0](#v120)
- [v1.2.1](#v121)
- [v1.2.2](#v122)
- [v1.2.3](#v123)
- [v1.2.4](#v124)
- [v1.2.5](#v125)
- [v1.3.0](#v130)
- [v1.3.1](#v131)
- [v1.3.2](#v132)
- [v1.4.0](#v140)
- [v1.4.1](#v141)
- [v1.5.0](#v150)
- [v1.5.1](#v151)
- [v1.5.2](#v152)
- [v1.5.3](#v153)
- [v1.5.4](#v154)
- [v1.5.5](#v155)
- [v1.6.0](#v160)
- [v1.7.0](#v170)
- [v1.7.1](#v171)
- [v1.8.0](#v180)
- [v1.9.0](#v190)
- [v1.9.1](#v191)
- [v1.9.2](#v192)
- [v1.10.0](#v1100)
- [v1.10.1](#v1101)
- [v1.11.0](#v1110)
- [v2.0.0](#v200)
- [v2.1.0](#v210)
- [Общие планы](#общие-планы)
- [На подумать](#на-подумать)

## v1.0.0

- [x] Установка: `make build`, Docker (GHCR), бинарники GitHub Releases; `/setup`, миграции SQLite (`001`…`019`)
- [x] Пользователи: регистрация, сессии, API-токены, админка (пользователи, бэкапы, диагностика), audit log
- [x] Счета, категории, операции (доход / расход / перевод, `future`), долги, кредиты с графиком и автосписанием
- [x] Импорт CSV/XLSX (Cubux), экспорт CSV, статистика, контекстные сводки
- [x] Уведомления Telegram и MAX; шаблоны и расписание
- [x] UI: SvelteKit, ru/en, светлая/тёмная тема, PWA; REST API + OpenAPI, Redoc на `/docs`
- [x] Документация: [docs/](docs/) — установка, модель данных, UI-гайды

## v1.1.0

- [x] [Сброс и восстановление пароля](roadmap/password-reset.md) — запрос на странице входа, уведомление админу, сброс в админке
- [x] [Адаптация под мобильные браузеры](roadmap/mobile-web.md) — responsive UI, карточки, touch-targets
- [x] [Списание ретро-платежей](roadmap/credit-retroactive-debit.md) — `retroactive_debit_count` при создании кредита
- [x] Кредиты: редактирование сумм в графике (`PATCH /credits/{id}/schedule`), восстановление укороченных графиков
- [x] Переводы: комиссия, системная категория «Комиссия»; фильтры по дате в TZ пользователя
- [x] UI: `ToggleSwitch`, фильтр категорий по типу, редактирование перевода, сводка счёта с переводами
- [x] [Release notes](docs/release-notes-v1.1.md) · [демо-стенд](https://buhgalter-demo.kai-zer.ru/)

## v1.1.1

- [x] Поддержка `.env`; `BUHGALTER_ALLOWED_HOSTS` для доступа без reverse proxy
- [x] OpenAPI (`/docs`, `/docs/openapi.yaml`) без авторизации
- [x] «Счета» в верхнем меню; страница `/wallets` — список счетов
- [x] Мелкие правки UI: курсор на кнопках, подсветка активного раздела меню

## v1.2.0

- [x] [Ипотека (MVP)](roadmap/mortgage.md) — тип `mortgage`, взнос, расчёт суммы кредита
- [x] Автосписание кредитов по `debit_time_local`; банк кредита в API/UI
- [x] Периодические операции — страница `/recurring-operations`
- [x] Восстановление БД из бэкапа на `/setup`; «сделать основным» в списке счетов
- [x] UI: хлебные крошки, прогноз баланса на главной, админка в «Настройки → Админка»
- [x] Триггер уведомлений `password_reset` для администраторов

## v1.2.1

- [x] Docker: bind mounts `./data`, `./backups`, `./logs`; entrypoint uid 1000; [миграция](docs/install/docker.md#docker-bind-mount-migration)
- [x] `BUHGALTER_LOG_MODE`; поле `error.field` в JSON-ошибках API
- [x] Ипотека: ежедневные проценты, `POST /credits/schedule/preview`, ручной платёж из договора
- [x] UI: `RowActionsMenu`, редактирование операций, `FilterPanel` на мобильных, кеш справочников
- [x] [Release notes](docs/release-notes-v1.2.1.md) · [ui-row-actions](docs/ui-row-actions.md) · [ui-stats](docs/ui-stats.md) · [transactions-display](docs/transactions-display.md)

## v1.2.2

- [x] Проверка версии раз в сутки — попап для админов о бэкапе и release notes ([release notes](docs/release-notes-v1.2.2.md))
- [x] `/stats` → «По категориям»: отдельные секции доходов и расходов ([ui-stats](docs/ui-stats.md))
- [x] Кнопки-иконки Доход / Расход / Перевод вместо общего «Операция» ([transactions-display](docs/transactions-display.md), [ui-row-actions](docs/ui-row-actions.md))
- [x] Разобраться с долгой загрузкой страниц — денормализация баланса, batch SQL, индексы, кеш middleware, `GET /api/v1/ui/meta` ([release notes](docs/release-notes-v1.2.2.md))
- [x] полностью покрыть код тестами e2e
- [x] [Активация future-операций в фоне](roadmap/activate-future-transactions.md) — убрать `ActivateDueFutureTransactions` из hot-path каждого запроса
- [x] отключить постоянные запросы api/v1/admin/password-reset-requests
- [x] Убрать поле "Разница", дублирует баланс
- [x] Страница счёта, список операций (например яндекс). При клике в операции перевода на счёт, с которого был перевод в данный счёт - не переходит на страницу другого счёта. Но при клике на счёт, на который был перевод с текущего счёта - переходит на другой счёт верно

## v1.2.3

- [x] Добавить кнопку "Повторить" в списке операций (в меню ...)
- [x] В окне перевода — при выборе счёта удалять его из второго селекта
- [x] В полях ввода суммы — placeholder вместо `0.00` (единообразно по всему проекту)
- [x] Перевод со страницы счёта: в «Откуда» — текущий счёт; на главной и в «Все операции» — основной
- [x] Периодические операции: время по умолчанию 08:00 (часовой пояс пользователя)
- [x] Баг: периодическая операция появляется в списке, но баланс не изменяется
- [x] Баг: автосписание кредита — операция в БД с временем `debit_time_local`, не 00:00
- [x] [Release notes](docs/release-notes-v1.2.3.md) · [transactions-display](docs/transactions-display.md) · [ui-row-actions](docs/ui-row-actions.md)

## v1.2.4

- [x] Страница диагностики - время сборки тоже в человеческий формат. И взять за правило - везде время выводить ТОЛЬКО в формате 01.01.2026 12:13:14
- [x] Окно сброса пароля (при переходе из уведомления) - не закрывавется на кнопку "Отмена"
- [x] Из админки пропали кнопки "Поддержать проект" и "Репозиторий"
- [x] Привести даты к одному формату: 31.12.2026
- [x] Привести дату-время к одному формату: 31.12.2026 12:00:00. В списке операций и в уведомлениях - секунды не выводить.
- [x] Глобально по проекту сделать хлебные крошки:. Все страницы наследуются от главной. Далее по разделам. 
- [x] Кнопка "Сегодня" в календаре. Мелкие UI исправления
- [x] Исправить релизы докера (архитектуры и ОС)
- [x] API-токены: полное покрытие тестами (юнит, интеграционные, e2e). Ограничения на отзыв (чужой токен). Поддержка даты истечения (может быть бессрочный, тогда выводить при создании уведомление - что это РИСКОВАНО). По умолчанию - месяц.
- [x] Тесты пакета internal/user
- [x] В шаблон сообщения о запросе сброса пароля (для мессенджеров) - добавить ссылку для прямого перехода на страницу. При отсутствии внешнего URL - указываем что нет внешней ссылки "настройте внешний URL в админке"
- [x] Из экспорта в "Сумма" убрать лишние символы (сейчас "237.97_-₽"), надо оставить просто число с дробной частью. Суммы - в одном столбце.
- [x] На главной странице (десктоп) "Общий баланс" и "Долги" можно объединить в одну строку (горизонтально). Сейчас получается что много пустого места справа в каждом блоке. На мобилке оставить два блока
- [x] На главной странице скрывать планивые операции под спойлер (10 штук). Спойлер свёрнут по умолчанию. Прошлые операции - тоже в спойлер обернуть, но открытый по умолчанию, и тоже 10 штук. Кнопка "Все операции"
- [x] Шаблоны сообщений - разбить на блоки и сохранять каждый отдельно
- [x] Отдельный компонент пагинации · [ui-pagination.md](docs/ui-pagination.md)
- [x] [Release notes](docs/release-notes-v1.2.4.md) · [date-time-display](docs/date-time-display.md)

## v1.2.5

- [x] Единая система in-app toast-уведомлений (успех, ошибка, предупреждение) · [ui-toast.md](docs/ui-toast.md)
- [x] Многоуровневое меню сверху · [ui-navigation.md](docs/ui-navigation.md)
- [x] Сортировка в плановых операциях на главной, от новых к старым.
- [x] Баг. Создаётся АПИ-токен с датой истечения в прошлом. Надо блокировать в календаре прошлые даты, включая сегодня. Это отдельным параметром в компоненте "Календарь" задаётся.
- [x] [Release notes](docs/release-notes-v1.2.5.md) · [ui-toast.md](docs/ui-toast.md) · [ui-navigation.md](docs/ui-navigation.md) · [date-time-display.md](docs/date-time-display.md)

## v1.3.0

- [x] [Статус пользователя](roadmap/user-status.md) — модерация регистрации, блокировка, меню «⋯» в админке, уведомления админам и плашка
- [x] [Учёт дохода по кредиту в балансе](roadmap/credit-principal-income.md) — переключатель при создании потребительского кредита; блокировка, если в графике есть платёж с датой в прошлом
- [x] [Кредитная карта](roadmap/credit-card.md) — тип счёта · [ui-credit-cards.md](docs/ui-credit-cards.md)
- [x] Навести порядок в SQL — фазы 0–4: правило ([docs/sql-access.md](docs/sql-access.md)), sqlc, CI `inline-sql-check`
- [x] [Недостаток средств в уведомлениях](roadmap/balance-shortfall-notifications.md) — проверка баланса, суффикс «не хватает {amount}», настройка «Отрицательный баланс»
- [x] Во все шаблоны сообщений добавить URL. Тут немного посложнее, потому что нужно формировать ссылку в зависимости от уведомления (ссылка на кредит, ссылка на долг и т.д.)
- [x] Баг. При удалении операции "Взял в долг", "Дал в долг" - операция удаляется. Долг остаётся. Если это была единственная операция - обнулять и удалять долг. Если это была не единственная операвция - пересчитывать балансы и долг. Нельзя удалять первую операцию (взятие или дача в долг), если есть ещё операции по этому долгу.
- [x] [Бюджет](roadmap/budget.md) — помесячные лимиты (`month`, `copy_forward`), план vs факт, копирование между месяцами, уведомления `budget_threshold`, страница `/budget`, колонки в `/stats`, виджет на главной · [budget.md](docs/budget.md) · [ui-budget.md](docs/ui-budget.md)
- [x] [Архивация и удаление счётов](docs/wallets-archive-delete.md) — soft-delete, автоперевод остатка (`cash`/`bank`), правила для `credit_card`, вкладка «Удалённые»
- [x] Везде, где выводятся суммы - добавить форматирование. Все суммы (отображение) должны проходить через компонент форматирования (пробелы, точка, знак валюты). Сделать это универсальным компонентом и использовать везде. Записать в документацию
- [x] В мобике меню слишком длинное получается, если раскрыть подменю, надо подумать. Надо наверное в мобилке при нажатии на меню - выводить его чуть нижже. В общем надо тестировать
- [x] В мобилке на главной счета скрыть под спойлер
- [x] [Поддержание баланса](roadmap/maintaining-balance.md)
- [x] переверстать /stats, блоки горизонтальными сделать
- [x] основной контейнер на страницах сделать шире на десктопе
- [x] [Release notes](docs/release-notes-v1.3.0.md) · [budget.md](docs/budget.md) · [ui-credit-cards.md](docs/ui-credit-cards.md) · [accounts-archive-delete.md](docs/wallets-archive-delete.md) · [balance-maintenance.md](docs/balance-maintenance.md) · [api/user-status.md](docs/api/user-status.md) · [sql-access.md](docs/sql-access.md)

## v1.3.1

- [x] Добавить иконку "Караоке (микрофон) в категории
- [x] Окно "Редактировать операцию" - календпрь уходит за границы экрана вниз. Его надо открывать вверх, сейчас он открывается вниз
- [x] /transactions - разделить плановые (скрыть под спойлер), и под ними отдельным блоком "Прошлые операции"
- [x] В верхнее меню добавить "Операции"
- [x] Автопополнение: ✓ заменить на Автопополнение: Яндекс (имя счёта, откуда пополняется). При отключенном автопополнении - ничего не выводить
- [x] В выпадающие списки добавить иконки (счета, категории, подкатегории)
- [x] категорию "Перевод" сделать системной категорией, без подкатегорий. Это операции по своей сути - "Перевод между своими счетами". В неё нельзя добавлять пользовательские операции вручную (как и в любые системные). Если такая категория есть уже - просто изменить её на системную, и иконка - двойная стрелка. Как на кнопке "Переавод". Если у пользователя уже есть в категории "Перевод" операции, которые не являются переводом между своими счетами - создать категорию "Переводы", не системную а обычную.
- [x] Страница списка счетов и главная. Два блока в спойлерах с подписями «Мои средства» и «Кредитные средства» (мобилка и десктоп): (1) наличные и банковские в одной сетке — сначала наличные, затем банки; (2) кредитные карты — отдельный спойлер ниже. Карточки внутри блоков — как сейчас
- [x] Убрать поле ввода "Новая подкатегория" если подкатегория выбрана уже
- [x] Список операций. Делаем универсальный компонент. Не относится к кредитам
    - столбцы: Дата-время, счёт, категория, сумма, описание, действия
    - В списке операций - в столбец "Категория" добавить подкатегорию, что бы было так "* Категория -> * Подкатегория" где * это иконка
    - На странице долга - "Связанные операции" переименовать в "Последние операции" и вывести тут этот же компонент, но с учётом всех ограничений операций по долгам (описано в документации должно быть)
    - на всех страницах список операций должен в итоге иметь одинаковую вёрстку, сейчас везде всё по разному
- [x] Бюджет: Вёрстка в окне создания:
    - Десктоп:
        - 1 строка - название и область
        - 2 строка - при выборе "Все расходы" - только сумма. При выборе "Категория" - Категория и сумма. При выборе "Подкатегория" - категория, подкатегория и сумма
        - 3 строка - Счёт, порог уведомлений и переключатель "Активен"
        - 4 строка - переключатель копирования
    - Мобилка:
        - 1 строка - название
        - 2 строка - область
        - 3 строка - при выборе "Все расходы" - только сумма. При выборе "Категория" - Категория. При выборе "Подкатегория" - категория
        - 4 строка - при выборе "Все расходы" - нет строки. При выборе "Категория" - сумма. При выборе "Подкатегория" - подкатегория
        - 5 строка - при выборе "Все расходы" - нет строки. При выборе "Категория" - нет строки. При выборе "Подкатегория" - сумма
        - 6 строка - Счёт
        - 7 строка - Порог впедомлений
        - 8 строка - Переключатель "Активен"
        - 9 строка - Переключатель копирования
- [x] [Release notes](docs/release-notes-v1.3.1.md) · [transactions-display.md](docs/transactions-display.md) · [categories-and-icons.md](docs/categories-and-icons.md) · [ui-navigation.md](docs/ui-navigation.md) · [ui-budget.md](docs/ui-budget.md) · [ui-balance-maintenance.md](docs/ui-balance-maintenance.md)

## v1.3.2

- [x] Фикс добавления кредитов: 
    - сумма, вводимая вручную
    - первый платёж сегодня
- [x] Окно "Расход"/"Доход" - порядок ввода
- [x] Вёрстка в бюджете (мобюилка)
- [x] [Release notes](docs/release-notes-v1.3.2.md) · [ui-credits.md](docs/ui-credits.md) · [transactions-display.md](docs/transactions-display.md) · [ui-budget.md](docs/ui-budget.md)

## v1.4.0

- [x] [Android-клиент](docs/android-client.md) — [roadmap](roadmap/android-client.md), [UI](docs/android-client-ui.md), [платформа](docs/android-client-platform.md)
- [x] Начальный остаток на счёте при редактировании
- [x] [Точечное обновление UI при refresh](roadmap/android-incremental-ui-updates.md) — assignIfChanged, path-aware refCacheUpdate, SWR на вебе
- [x] Статистика: подкатегории под спойлером (web + Android)
- [x] БАГ. Уведомления по долгам: формулировка по направлению («вернуть» / «получить») и «сегодня» вместо «через 0 дн.»
- [x] БАГ. Select / Combobox / DateTimePicker: выпадающий список «отрывался» от поля (label внутри `.relative`; заметно на Android в профиле) — [ui-dialogs.md](docs/ui-dialogs.md)
- [x] «Уже платил по графику» — только если в preview есть платежи в прошлом (web + Android)
- [x] Web e2e Playwright — расширенное покрытие основных экранов
- [x] Тема «Как на устройстве» (`system`) — default; синхронизация UI с темой ОС (web + Android)
- [x] Вернуть «Главная» в верхнее меню (в самое начало)
- [x] Периодические операции - кнопка добавить - перенести наверх (как везде)
- [x] [Release notes](docs/release-notes-v1.4.0.md) · [ui-api-cache.md](docs/ui-api-cache.md) · [ui-dialogs.md](docs/ui-dialogs.md) · [ui-budget.md](docs/ui-budget.md) · [ui-credit-cards.md](docs/ui-credit-cards.md) · [budget.md](docs/budget.md)
- [x] Сортировка «Мои средства» на главной и `/wallets`: `cash` → `bank`, внутри типа основной счёт первым ([ui-credit-cards.md](docs/ui-credit-cards.md))
- [x] Кредитную карту нельзя сделать основным счётом (API + UI web/Android; миграция снимает ошибочный primary)
- [x] Бюджет. Добавление/редактирование. При выборе категории/подкатегории (в зависимости от типа, включая выбор общего бюджета) выводить уже потраченую сумму, если это текущий или прошлый месяц, согласно фильтру. Веб и Android

## v1.4.1

- [x] Docker CI: ускорение multi-arch сборки — кросс-компиляция на `BUILDPLATFORM` (без QEMU для npm/Go), кэш слоёв (`type=gha` + `ghcr.io/...:buildcache`), `.dockerignore` ([install/docker.md](docs/install/docker.md))
- [x] Android: офлайн — кеш карточки кредита; outbox: мелочи по кредитам (без create), settle долга, CRUD периодических
- [x] Сортировка счетов в выпадающих списках
- [x] Недостающие иконки категорий
- [x] Редактирование подкатегорий
- [x] Увеличить кредитный лимит — отдельная операция «Изменить лимит» ([ui-credit-cards.md](docs/ui-credit-cards.md))
- [x] Автопополнение не в текущий момент а в момент когда выставлено время операции
- [x] Android: DELETE через native HTTPS (`SslTrust`) — ответ 204 без тела больше не считается ошибкой (удаление переводов/операций)
- [x] Любая комиссия привязывается к операции, и удалить/отредактировать её нельзя
- [x] В поля ввода суммы добавить возможность складыва/вычитать
- [x] Android: своя клавиатура суммы (`MoneyKeypad`) с `+` / `−` — системная decimal часто без «+»
- [x] Android: кнопка биометрии на экране PIN — в нижнем левом углу клавиатуры (иконка отпечатка)
- [x] БАГ. Android: после `adb install -r` сессия слетала — `warmRefCache` до `initAuthToken` слал запросы без Bearer, 401 вызывал `clearAuthToken` и удалял токен из Secure Storage
- [x] БАГ. Web/Android: после удаления/редактирования операции не обновлялись балансы (Android — и список до sync) — web: silent `load`/`loadAll`; Android: `afterOnlineWrite` → `dataRefreshTick` во всех offline wrappers
- [x] [Release notes](docs/release-notes-v1.4.1.md) · [ui-credit-cards.md](docs/ui-credit-cards.md) · [transactions-display.md](docs/transactions-display.md) · [android-client-platform.md](docs/android-client-platform.md) · [categories-and-icons.md](docs/categories-and-icons.md) · [balance-maintenance.md](docs/balance-maintenance.md) · [install/docker.md](docs/install/docker.md)

## v1.5.0

- [x] [Подписки](roadmap/subscriptions.md) — отдельный экран поверх периодических операций (сводка «в месяц», очередь из 3 дат `upcoming_run_ats`)
- [x] [Перехват уведомлений банка](roadmap/notification-intercept.md) — Android, push → черновик операции (last4/банк→счёт)
- [x] [Магазины, теги](roadmap/shops-tags.md) — справочник + теги; магазин из чека — follow-up после сканера
- [x] [Включение/отключение функционала в админке](docs/feature-toggles.md) — флаги модулей + правило для новых фич ([план](roadmap/feature-toggles.md))
- [x] [Шаблоны операций](roadmap/transaction-templates.md) — именованные пресеты для быстрого ручного добавления
- [x] Учёт подписок и периодических операций текущего месяца в плановом остатке (`forecast_balance`); подпись «С учётом плановых / подписок / обоих»
- [x] [Release notes](docs/release-notes-v1.5.0.md) · [subscriptions.md](docs/subscriptions.md) · [feature-toggles.md](docs/feature-toggles.md) · [transactions-display.md](docs/transactions-display.md) · [android-client-platform.md](docs/android-client-platform.md)

## v1.5.1

- [x] Исправление работы при клонировании Android-приложения
- [x] Исправление тормозов в UI на Android
- [x] БАГ. Перехват уведомлений: привязка банк→счёт — один банк нельзя выбрать у нескольких счетов (сбрасывает предыдущий). Нужно many-to-one: несколько счетов одного банка (напр. 3 в Т-Банке, 2 в Сбере)
- [x] Android виджеты: суммы скрывались при включённом PIN даже после разблокировки — скрытие только пока нужен lock screen (`shouldHideWidgetAmounts`); опция **«Показывать виджеты при блокировке»** в Настройки → Безопасность (по умолчанию выкл.). «Мои средства» → `/wallets`; «Скоро» — кредит, долг, плановые, подписки, периодические (до 5 ближайших)
- [x] БАГ. Android: экран выбора счёта для виджета «Счёт» — тема DayNight (палитра виджетов) и отступ под status bar
- [x] БАГ. Android виджеты: форматирование сумм везде как в UI (`1 500.00 ₽`), не только в «Мои средства»
- [x] Android виджет «Мои средства»: подпись строки кредитных карт — «Кредитные средства» (не «Карты»). Три строки — наличные, банковские карты, кредитные средства
- [x] Android: SMS-перехват покупок банка — после push MVP ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] БАГ. Android: офлайн-добавление операций — после онлайн-write форма без счёта/категории. Списки `/wallets` сохраняются; пустые — seed из `ui/meta`; регресс-тесты `offline-form-after-write`
- [x] БАГ. Android: подкатегории — устаревший ref-cache после создания (UUID вместо имени; «имя занято» при повторном добавлении)
- [x] БАГ. Web: категории и справочники — устаревший ref-cache после записи (список не обновлялся до фоновой revalidate; e2e categories)
- [x] БАГ. Android: SMS банка через приложение «Сообщения» не попадали в черновики (allowlist только bank app; заголовок «Ваш Т-Банк»)
- [x] БАГ. Android: перевод — кнопка «Вся сумма» неактивна после смены исходящего счёта (устаревший баланс в кэше /wallets)
- [x] Android: единый источник балансов — `GET /dashboard` обогащает `listAccounts`/`getAccount` и патчит сохранённые списки счетов при обновлении dashboard
- [x] БАГ. Плановый остаток: еженедельные подписки учитывали только одно списание в текущем месяце вместо всех оставшихся (`forecast_balance` / `upcoming_run_ats`)
- [x] [Release notes](docs/release-notes-v1.5.1.md) · [android-client-platform.md](docs/android-client-platform.md) · [android-client.md](docs/android-client.md) · [ui-navigation.md](docs/ui-navigation.md) · [notification-intercept.md](roadmap/notification-intercept.md)

## v1.5.2

- [x] БАГ. Web: календарь в подписках (и везде с выбранной датой) — не перелистывал месяцы: `$effect` в `DateTimePicker` сбрасывал `viewMonth` при навигации
- [x] БАГ. Android: после правки операции на web (разбиение) на главной оставалась одна операция, пока несколько sync/перезапусков — список всех операций и счёта уже показывали две
- [x] CI/act: тесты SQLite — шаблон мигрированной БД + `synchronous=OFF`; `go test -timeout 30m` (иначе act упирался в 10m на goose/fsync)
- [x] БАГ. Android: после оплаты кредита в списке оставался только один (синхронизация не чинила, помогал перелогин) — `onCreditUpdated` больше не засевает одноэлементный список; ручной sync обходит SWR-кеш
- [x] БАГ. Android: офлайн нельзя открыть должника (и другие карточки разделов) — снимки GET больше не стираются после write; прогрев тянет списки и карточки; `getDebtor` собирает деталь из локальных долгов
- [x] Доработка синхронизации — лента изменений операций (`GET /sync/transaction-changes`): добавление/правка/удаление доходов и расходов (в т.ч. долги и кредиты) подтягивается в Android-кеш по id
- [x] [Release notes](docs/release-notes-v1.5.2.md) · [android-client-platform.md](docs/android-client-platform.md) · [ui-api-cache.md](docs/ui-api-cache.md) · [data-model.md](docs/data-model.md)

## v1.5.3

- [x] БАГ. Xiaomi (штатный клон / двойные приложения): клон сразу падает, затем чёрный экран; то же у оригинала. После удаления клона, сброса данных и переустановки из релиза — снова чёрный экран на минуты, затем вход **с теми же данными**, хотя сессия должна была сброситься.
- [x] OEM-клон (MIUI/HyperOS Dual Apps, user 999) не запускает WebView/Capacitor — нативный экран «клонирование не поддерживается»
- [x] Клон не трогает Keystore/сессию оригинала (не удалять unprefixed ключи Secure Storage при миграции)
- [x] После удаления приложения сессия и кеш не восстанавливаются из бэкапа ОС (`allowBackup=false`, исключение cloud/device-transfer, маркер в `no_backup`)
- [x] Холодный старт не висит на чёрном экране: системный сплэш сразу отпускается (в т.ч. night); WebView непрозрачный + important renderer; без блокирующих Google Fonts; Keystore виджетов не на UI-потоке; WorkManager initializer отключён; wipe только если ОС восстановила данные
- [x] БАГ. Автопополнение в `date_desc` оказывалось ниже триггера (выглядело старше операции); должно быть позже триггера и выше в ленте
- [x] [Release notes](docs/release-notes-v1.5.3.md) · [balance-maintenance.md](docs/balance-maintenance.md) · [android-client.md](docs/android-client.md) · [android-client-platform.md](docs/android-client-platform.md)

## v1.5.4

- [x] БАГ. Экспорт с одного сервера → импорт на другой: строки с системными категориями (Кредиты, Подписки, Долги, Комиссия, …) падают с `system category is read-only` — импорт мапит на системную категорию и пытается создать подкатегорию
- [x] Нативный экспорт/импорт «Бухгалтер»: полный перенос учёта между инстансами — счета (тип, банк, лимит, начальный остаток, автопополнение), операции (время, магазин, теги, комиссия перевода), справочники категорий/магазинов/тегов, кредиты с графиком, долги, подписки, периодические, бюджеты, шаблоны
- [x] Превью импорта: `valid_rows` — строки файла, `list_rows` — записи в журнале (перевод — две записи)
- [x] Профиль: кнопка «Удалить данные» — сброс учёта к состоянию нового пользователя (операции, счета, долги, кредиты и остальное; логин и профиль сохраняются)
- [x] БАГ. Импорт помечает как дубли разные операции с одной датой, суммой, счётом и категорией (без времени, описания, подкатегории и счёта назначения). Два автобуса в один день и два перевода с одного счёта пропускались — после импорта балансы расходятся, особенно у кредитных карт
- [x] Android: перехват уведомлений платёжных приложений (MIR Pay, Samsung Pay, СБПэй, Google Wallet, Huawei Wallet, Mi Pay, ЮMoney) — тот же пайплайн черновиков; счёт по last4 / банку в тексте ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] Android: из черновиков перехвата — перевод между счетами (пара расход + пополнение, одна сумма) ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] CI: GitHub Actions на Node 24; Node.js для сборки UI по-прежнему 22
- [x] [Release notes](docs/release-notes-v1.5.4.md) · [import/buhgalter.md](docs/import/buhgalter.md) · [import/cubux.md](docs/import/cubux.md) · [android-client.md](docs/android-client.md) · [android-client-platform.md](docs/android-client-platform.md) · [notification-intercept.md](roadmap/notification-intercept.md) · [data-model.md](docs/data-model.md)

## v1.5.5

- [x] БАГ. Android: после перевода между счетами в черновиках пара списание+пополнение показывалась как три карточки; чекбоксы ничего не делали; создание и удаление зависали
- [x] БАГ. Android: черновики перевода — «Создать перевод» без стиля кнопки и кривая вёрстка; в меню счётчик 2 при одной карточке пары
- [x] [Release notes](docs/release-notes-v1.5.5.md) · [android-client.md](docs/android-client.md) · [android-client-ui.md](docs/android-client-ui.md) · [android-client-platform.md](docs/android-client-platform.md) · [notification-intercept.md](roadmap/notification-intercept.md)

## v1.6.0

- [x] БАГ. Счётчик операций расходился с импортом и между вебом и Android: перевод считался двумя записями, комиссия — отдельно, а лента синхронизации Android прибавляла к `meta.total` уже учтённые строки. В журнале перевод — одна операция, комиссия в счётчик не входит; сами записи в БД не меняются
- [x] Android: черновики перехвата без чекбоксов и без «удалить выбранные»; у карточки перевода кнопка «Удалить», как у остальных ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] `make act-keep-image` / `make act-prune` — label + keeper-контейнер, чтобы prune не сносил образ act
- [x] Android: quick-actions в шторке для черновиков из перехвата уведомлений (принять / отклонить без открытия приложения); тумблер «Уведомления в шторке» в настройках банковских уведомлений — follow-up к [notification-intercept.md](roadmap/notification-intercept.md)
- [x] [Привязать операцию к оплате кредита](roadmap/credit-payment-link.md) — как у подписок: категория «Кредиты» в форме (вместо подкатегорий — список кредитов) + «Сделать платежом» из журнала; автобэкфилл категории у старых платежей графика
- [x] Доработка формы платежа по кредиту: при категории «Кредиты» скрыть магазин/теги/описание; время сразу под датой (без спойлера)
- [x] Android: история уведомлений — либо «Создать операцию», либо «Создать перевод» (уникальная пара в истории, как у черновиков) для строк, которые парсятся как расход/доход; чтобы заново оформить после удаления черновика без ручного ввода суммы ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] БАГ. Android UI: выпадающие списки (подкатегории и остальные) — при открытии сначала раскрываются вниз, потом прыгают вверх. Держать направление: вниз по умолчанию; вверх только если у низа экрана нет места. После открытия положение не менять при скролле
- [x] БАГ. Android UI: при возврате из другого приложения (фокус в поле суммы, видна своя клавиатура) всплывает системная — полностью запретить системную клавиатуру там, где используется своя
- [x] Каталог банков: ВБРР (привязка счёта + перехват push/SMS)
- [x] [Release notes](docs/release-notes-v1.6.0.md) · [credit-payment-link.md](roadmap/credit-payment-link.md) · [ui-credits.md](docs/ui-credits.md) · [android-client.md](docs/android-client.md) · [android-client-platform.md](docs/android-client-platform.md) · [notification-intercept.md](roadmap/notification-intercept.md) · [import/buhgalter.md](docs/import/buhgalter.md)

## v1.7.0

- [x] [Живые обновления UI](roadmap/realtime-updates.md) — **веб:** WebSocket (запасной SWR с cooldown); сервер пушит `invalidate`, вкладка не долбит GET; REST остаётся для CRUD. **Android:** пока без сокета — SWR cooldown ~1 мин, как сейчас
- [x] Cooldown фонового SWR на вебе (60 с) + не revalidate скрытую вкладку; при живом сокете — без фонового revalidate на каждый GET
- [x] `GET /api/v1/realtime` + hub на сервере; публикация после мутаций, import job и scheduler
- [x] Документация nginx (`Upgrade` для `/api/v1/realtime`)
- [x] `import.progress` / `done` / `failed` по WebSocket (веб: буфер события по job_id + poll 1,2 с как fallback)
- [x] Точечный `invalidate`: `hint_paths` / `entities` по типу мутации — клиент не перечитывает весь экран
- [x] После reconnect — догон `GET /sync/transaction-changes` + soft-reload открытого экрана
- [x] E2E: две вкладки — операция в одной, баланс во второй без F5
- [x] БАГ. Импорт CSV: `import.done` через `$effect` опаздывал относительно следующего WS-кадра `invalidate` — экран не доходил до «Импорт завершён». Фикс: sync-подписка `subscribeImportRealtime` в onmessage + `markLocalMutation` на done до echo-invalidate; poll остаётся fallback
- [x] Точечный realtime `invalidate` (`hint_paths` / `entities`) — без refetch всего экрана на каждое событие
- [x] Веб-главная: empty-state под общим балансом, если нет ближайших подписок/периодических (прогноз совпадает с балансом)
- [x] Android: попап «Версии» показывал старый `current_version` после апгрейда сервера — `GET /version/check` попадал в SWR ref-cache (синхронный stale + суточный throttle); исключён из кеша, клик по версии форсирует сеть
- [x] БАГ. Уже привязанная к подписке операция в меню строки всё ещё предлагала «Сделать подпиской» / «Прикрепить к подписке» — скрыты при наличии `subscription_id` (web и Android)
- [x] БАГ. Android: SMS «Ваш Т-Банк» (и др.) не попадали в историю / скан шторки — Messages пишет тело в MessagingStyle `EXTRA_MESSAGES`, а не в `EXTRA_TEXT`; пустые extras отбрасывались. Фикс: разбор MessagingStyle + Unicode-дефисы в нормализации отправителя + расширенный allowlist SMS-приложений ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] БАГ. Привязка операции к подписке не сдвигала очередь `upcoming_run_ats`: раннее списание банка оставалось «лишним», а ближайший платёж (завтра) всё ещё планировался. Фикс: attach закрывает ближайший слот, если дата операции в его окне; история вне окна только линкуется
- [x] БАГ. Веб: после создания операции `/wallets` показывал балансы `0.00` (e2e `create account → add expense → see balance`). Причина: `preserveAuthMe` + seed счетов из `ui/meta` без балансов в SWR при живом WebSocket (revalidate выключен). Фикс: полный `clearRefCache` на мутациях веба; seed `/wallets*` из meta отключён ([ui-api-cache.md](docs/ui-api-cache.md))
- [x] [Release notes](docs/release-notes-v1.7.0.md) · [realtime-updates.md](roadmap/realtime-updates.md) · [ui-api-cache.md](docs/ui-api-cache.md) · [install/nginx.md](docs/install/nginx.md)

## v1.7.1

- [x] CI/release: `goreleaser` ждёт и `android-apk`, и `docker`; на теге не гоняем повторный `test` / `ci.yml` (только сборка релиза)
- [x] CI: push в ветки снова запускает `ci.yml` (`branches` + `tags-ignore`, иначе GitHub не шлёт workflow на branch push)
- [x] БАГ. Веб: главная могла показывать устаревшие балансы (`0.00`), страница счёта — актуальные. При живом WebSocket SWR не revalidate; первый connect не сбрасывал ledger-кеш. Фикс: invalidate ledger на первом `onopen`, грубый invalidate чистит ref-cache, dashboard патчит `/wallets*`+`/balance`, `listAccounts`/`getAccount` обогащают из dashboard; `hint_paths` для `/transfers` ([ui-api-cache.md](docs/ui-api-cache.md))
- [x] Сервер: Host `localhost` / `127.0.0.1` / `::1` не обходит ExternalAccess, если клиент не loopback
- [x] Сервер: ExternalAccess не доверяет `X-Forwarded-Host`; host берётся из `Host` (как ставит nginx) ([install/nginx.md](docs/install/nginx.md))
- [x] Сервер: бан пользователя удаляет не только сессии, но и API-токены ([user-status.md](docs/api/user-status.md))
- [x] В балансе отображать ещё с учётом кредитов в текущем месяце
- [x] БАГ. Плановый остаток: просроченная подписка прошлого месяца плюс списание текущего учитывались оба (`forecast_balance`)
- [x] Сервер: битый `expires_at` у API-токена считается истёкшим (fail-closed), а не бессрочным ([authentication.md](docs/api/authentication.md))
- [x] Сервер: смена пароля отзывает чужие сессии (текущая сохраняется; через API-токен — все сессии) ([authentication.md](docs/api/authentication.md))
- [x] Сервер: архивация/удаление cash/bank переводит остаток и меняет статус в одной транзакции ([accounts-archive-delete.md](docs/wallets-archive-delete.md))
- [x] Сервер: Create/Update/Transfer пишут операцию, теги и current_balance в одной транзакции
- [x] Сервер: платёж на кредитку проверяет лимит под блокировкой строки счёта
- [x] Сервер: списание подписки/периодики и сдвиг next_run — в одной транзакции (нет двойного списания при ошибке Mark)
- [x] Сервер: восстановление графика кредита учитывает `credit_kind` (ипотека не пересобирается как потребкредит)
- [x] Сервер: `credits.paid_amount` не превышает тело кредита при автосписании и платеже ([data-model.md](docs/data-model.md))
- [x] Сервер: импорт — `done` только после успешной записи статуса; `Idempotency-Key` без гонки дубля журнала ([cubux.md](docs/import/cubux.md))
- [x] Сервер: restore БД не удаляет `*.bak`, пока `Reopen` не успел; при ошибке открытия откат на прежний файл
- [x] Сервер: `Manager.Reopen` при ошибке `Open` не закрывает живой handle
- [x] Сервер: scheduler пишет lastRun кредита/подписок/периодики только после успешного ApplyDue
- [x] Сервер: notify dedup только `sent`; worker не активирует `future`, если плановые уведомления выключены ([notifications.md](docs/notifications.md))
- [x] БАГ. Сразу после создания операции главная/счета/список расходились (баланс и сама операция), через ~минуту сходились. GET успевал записать ответ в серверный кеш после инвалидации; клиентский SWR принимал in-flight ответ после `clearRefCache`. Фикс: эпоха кеша на сервере и в ref-cache ([ui-api-cache.md](docs/ui-api-cache.md))
- [x] БАГ. Android: в офлайне (список операций — перелистывание страницы, и то же глобально по приложению) вместо «Сервер недоступен» показывается сырой текст ошибки: код, URL запросов. Нужно единое человекочитаемое сообщение, без технических деталей
- [x] БАГ. Android: после отпечатка приложение часто само сворачивается; главная и меню (drawer) тормозят на несколько секунд. Фикс: quiet wake не `moveTaskToBack` после PIN/отпечатка/лаунчера; wake при PIN смотрит `AppLockNative`, не скрытие сумм виджетов; пауза отпечатка не flush/background-lock; heavy warm после ~1.8 с ([android-client-platform.md](docs/android-client-platform.md))
- [x] Сервер: долги и каталоги (merchant/tag/шаблоны операций) — несмапленная ошибка домена → **500**, не 200/201 с пустым телом
- [x] Сервер: бюджет — auto-copy на GET без 500 при гонке UNIQUE; создание бюджета и `budget_period` в одной транзакции
- [x] Сервер: apicache — инвалидация GET-кеша только после **успешных** мутаций (2xx), не после 4xx/5xx ([ui-api-cache.md](docs/ui-api-cache.md))
- [x] Сервер: `PUT /wallets/{id}` — некорректные суммы автопополнения (threshold/target) → 400, а не тихий 0
- [x] **Docs:** [Release notes](docs/release-notes-v1.7.1.md) · [CHANGELOG.md](CHANGELOG.md) · [ui-api-cache.md](docs/ui-api-cache.md) · [install/nginx.md](docs/install/nginx.md) · [android-client-platform.md](docs/android-client-platform.md)

## v1.8.0

- [x] [Графики /stats и нетто-капитал](roadmap/stats-charts-net-worth.md) — Chart.js на web; `GET /stats/net-worth`; блок на web и Android (без графиков)
- [x] [Правила категорий + очередь «разобрать»](roadmap/category-rules-inbox.md) — правила (категория → счёт, текст → категория); inbox без категории
- [x] БАГ. Не сохраняются настройки банковских карт и привязки их к счетам при переустановке приложения — `GET/PUT /user/notification-intercept/bindings` на сервере, синхронизация в Android при входе и при сохранении настроек
- [x] БАГ. Android: после переустановки «Синхронизировать» минутами тянет `GET /sync/transaction-changes` с `since_id=0` и проигрывает всю ленту (~десятки тысяч событий), UI тормозит. Фикс: после warm только `?watermark=1` / seek без apply; heavy-warm отложен (ручной sync и холодный кеш); фон — align, не paginated replay ([ui-api-cache.md](docs/ui-api-cache.md))
- [x] БАГ. Android: в карточке черновика перехвата кнопки «Создать операцию» / «Создать перевод» в одном ряду не на всю ширину
- [x] БАГ. Android: СМС банков из приложения «Сообщения» (`com.android.mms` и OEM) снова не попадают в черновики — allowlist/SMS sender map и remap заголовка
- [x] БАГ. Бюджет следующего месяца (напр. ноябрь): после удаления строка снова появлялась — `copy_forward` у прошлого месяца не сбрасывался, `summary` заново создавал копию
- [x] БАГ. Web: ссылка из уведомления `/subscriptions/{id}` (Telegram/MAX) — циклическая перезагрузка; маршрута не было (редактирование только на `/subscriptions?edit=`). Фикс: редирект `/subscriptions/{id}` → `?edit=`
- [x] БАГ. После create/update/delete операции или перевода балансы и список операций на открытых экранах (web + Android) расходились / обновлялись с задержкой до SWR-cooldown. Фикс: Android — `touchLedgerAfterTransactionMutation` + `afterOnlineWrite` на всех online-ветках; web — soft-reload после локальной мутации (`notifyRealtimeInvalidate`) и discard/retry in-flight GET при смене `cacheEpoch` ([ui-api-cache.md](docs/ui-api-cache.md))
- [x] БАГ. Web: deep link (напр. `/budget`) → авторизация → главная вместо исходного URL. Фикс: `?next=` при редиректе на `/login`, возврат после входа (`post-login-redirect.ts`)
- [x] БАГ. Web/Android: при выходе из профиля toast «Требуется авторизация» (иногда два) — `POST /auth/logout` не soft-reload’ит открытые экраны; `toast.fromError` глотает 401
- [x] БАГ. Android: при создании операции toast с английским native-текстом вроде «Host unreachable» — `isConnectionError` не ловил фразу, `toast.fromError` показывал сырой `err.message`. Фикс: расширен матчер native/OkHttp сообщений
- [x] **Docs:** [Release notes](docs/release-notes-v1.8.0.md) · [CHANGELOG.md](CHANGELOG.md) · [category-rules.md](docs/category-rules.md) · [ui-stats.md](docs/ui-stats.md) · [ui-api-cache.md](docs/ui-api-cache.md) · [README.md](README.md)

## v1.9.0

- [x] БАГ. Android: при запуске приложение сразу сворачивается (гонка quiet wake перехвата: sticky Intent extra + HyperOS bring-to-front без `onNewIntent`). Фикс: one-shot token, strip sticky extras, `onResume` → user engaged ([android-client-platform.md](docs/android-client-platform.md))
- [x] [UX polish](roadmap/ux-polish.md) — без полос прокрутки; PTR текущего экрана; classic / MaterialBased; radius + профиль. Реализовано; **soak ~неделя** — баги отдельными коммитами в 1.9.0
- [x] БАГ. Web/Android: на `/settings/notifications` кнопка показывает ключ `settings.notifications.save_all` вместо перевода. Нужны ключи ru/en + тест полноты i18n (литеральные ключи из UI — в обоих языках; `make ui-i18n-check`)
- [x] [Кнопки в Telegram / MAX](roadmap/telegram-max-buttons.md) — исходящие inline-кнопки TG/MAX (все типы по доке); конструктор DnD на web (global + per-template); Android — баннер «в веб»; webhook/CAP-6 — позже
- [x] Web: UI polish уведомлений — все блоки настроек под спойлерами; в шаблонах только enabled каналы; `toApiKeyboard` без `id` в payload
- [x] Web/Server: пресеты кнопок по `trigger_type`; у `balance_shortfall` — `{account_url}` + пресет «Открыть счёт»
- [x] Docs: Android 15+ «Конфиденциальные данные скрыты» при перехвате банковских push — раздел в [README.md](README.md) (Enhanced notifications / ADB `RECEIVE_SENSITIVE_NOTIFICATIONS`)
- [x] [Улучшение парсера уведомлений](roadmap/bank-notification-income-patterns.md) — ВТБ «Поступление», Сбер SMS «Перевод по СБП», валюта `р`, last4 из `СЧЁТ5159`; vitest ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] БАГ. Android: **Принять** в шторке черновика банка → «Не удалось отправить часть операций» + ⚠️; правка в форме — ок. Причина: ISO `transaction_date` vs API `YYYY-MM-DD HH:MM:SS` ([shade-accept-sync-failed.md](roadmap/shade-accept-sync-failed.md))
- [x] [Улучшение уведомлений в шторке](roadmap/notification-intercept.md#quick-actions-в-шторке-v160) — чистый «Магазин» из push (`extractMerchant`) + **Принять** снова открывает форму с prefill (не silent POST); Отклонить без изменений ([notification-merchant-strip.md](roadmap/notification-merchant-strip.md), [shade-accept-open-form.md](roadmap/shade-accept-open-form.md))
- [x] **Docs:** [Release notes](docs/release-notes-v1.9.0.md) · [CHANGELOG.md](CHANGELOG.md) · [notifications.md](docs/notifications.md) · [android-client-platform.md](docs/android-client-platform.md) · [README.md](README.md) · [shade-accept-sync-failed.md](roadmap/shade-accept-sync-failed.md)

## v1.9.1

- [x] [Улучшение перехвата уведомлений](roadmap/notification-intercept-harden.md) — единый gate черновиков и уведомлений бухгалтера; «перевод по»→расход / «от»→доход / пара→transfer; allowlist маркетплейсов без маркетинга; provisional без ложных сумм ([notification-intercept.md](roadmap/notification-intercept.md))
- [x] **Docs:** [Release notes](docs/release-notes-v1.9.1.md) · [CHANGELOG.md](CHANGELOG.md) · [android-client.md](docs/android-client.md) · [android-client-platform.md](docs/android-client-platform.md) · [README.md](README.md)

## v1.9.2

- [x] БАГ. `/docs` — Redoc «Invalid reference token: TransactionListResponse» (битый `$ref` у `GET /transactions/inbox`). Фикс: схема `TransactionList`; path-параметры `SubscriptionID` / `RecurringID`; e2e ждёт отрисованное меню, не пустой `<redoc>`
- [x] [Глобальные кнопки в шаблоне](roadmap/notification-template-global-buttons.md) — в каждом шаблоне TG/MAX кнопки по умолчанию всегда в сообщении: их можно переставлять, нельзя удалить; свои кнопки добавляются отдельно
- [x] [Алиасы магазинов](roadmap/merchant-aliases.md) — несколько имён и объединение уже созданных; в форме операции поиск по основному имени и алиасам, в списке только основное
- [x] [Android: скрыть раздел «Уведомления» в «Настройках»](roadmap/android-hide-notification-settings.md) — пункт настроек каналов TG/MAX убран с телефона; перехват банка остаётся
- [x] БАГ. Экспорт: `GET /api/v1/export` без `format` отдаёт Cubux; должен быть формат «Бухгалтер» ([export-default-format.md](roadmap/export-default-format.md))
- [x] **Docs:** [Release notes](docs/release-notes-v1.9.2.md) · [CHANGELOG.md](CHANGELOG.md) · [notifications.md](docs/notifications.md) · [data-model.md](docs/data-model.md) · [import/buhgalter.md](docs/import/buhgalter.md) · [android-client-ui.md](docs/android-client-ui.md) · [README.md](README.md)

## v1.10.0

- [x] [Сканер чеков](roadmap/receipt-scanner.md) — один функционал, Web + Android. QR 54-ФЗ читается на устройстве (камера и файл); состав — BYO [proverkacheka.com](https://proverkacheka.com/) (токен в админке, без токена модуль выключен); import и прикрепление к уже созданной операции, категории строк, дедуп, открепление. Магазин чека — тот же каталог, что у ручной операции: отдельного поля и фильтра точки нет. Подробно: [docs/receipt-scanner.md](docs/receipt-scanner.md)
- [x] Копирование бюджета на следующий месяц при сохранении — тумблер у уже наступившего месяца пишет только следующий месяц и выключает там копирование; месяц через один создаётся 1-го числа, если у следующего месяца копирование включено ([docs/budget.md](docs/budget.md))
- [x] Системный «Назад» с пуша или внешней ссылки теперь открывает главную, а не закрывает приложение ([docs/android-client-ui.md](docs/android-client-ui.md#кнопка-назад-android))
- [x] Главная Android при живом снимке dashboard теперь показывает сводку и «Нет соединения», а не заглушку «Сервер недоступен» и не второй такой же toast ([docs/android-client-ui.md](docs/android-client-ui.md#ошибка-загрузки-страницы))
- [x] Список магазинов: удаление убирает строку на месте, список не перезагружается и не прыгает в начало ([ui-stable-layout.md](docs/ui-stable-layout.md#список-магазинов))
- [x] Платёж по кредиту: в меню строки «Изменить время» вместо пунктов подписки; день операции и `debit_time_local` кредита не меняются ([transactions-display.md](docs/transactions-display.md#редактирование-дохода-и-расхода))
- [x] [Демо-вход Android](roadmap/android-demo-login.md) — кнопка «Войти в демо-режим» на экране адреса и на выборе входа; стенд `buhgalter-demo.kai-zer.ru`, учётка из README
- [x] Предупреждения сервера, которые handler пишет через пакетный `slog`, теперь попадают в `logs/app.log`, а не только в stdout

## v1.10.1

- [x] БАГ. Android: «Изменить время» у платежа по кредиту открывается в самом низу страницы, а не у края экрана (`ModalShell` без портала внутри `PullToRefresh`); в поле времени выбор открывается только по иконке часов, не по тапу на поле ([android-client-ui.md](docs/android-client-ui.md#модальные-окна-modalshell))
- [x] **Docs:** [Release notes](docs/release-notes-v1.10.1.md) · [CHANGELOG.md](CHANGELOG.md) · [android-client-ui.md](docs/android-client-ui.md) · [README.md](README.md)

## v1.11.0

- [x] [Семья / команда](roadmap/team-collaboration.md) — household `kind` family/team; личные + семейные счета; owner invite (ссылка/QR/код); [спека](roadmap/team-collaboration.md) зафиксирована
- [x] [Валюта счёта](roadmap/multicurrency.md) — `accounts.currency`, отдельно от `users.currency`; сводки и переводы без тихого смешения валют
- [x] [Редизайн веба и Android](docs/ui-visual-style.md) — все экраны в стиле справочников: группы с подсказками, списки одной карточкой, сводки плитками (`.stat-grid`), таблицы `.data-table`, бейджи статуса, футер с действиями, «Опасная зона»; хабы настроек и админки Android со значками и подсказками
- [x] БАГ. Сервер: кеш GET (`apicache`) дублировал все заголовки ответа, включая `Access-Control-Allow-Origin` и `Vary`; браузер отбрасывал кросс-доменные ответы (Android-UI в браузере, сторонние клиенты), веб с того же origin не затронут
- [x] БАГ. Android: экран «Черновики», открытый до загрузки пользователя (холодный старт, переход из уведомления), показывал «Включите перехват уведомлений», хотя перехват включён
- [x] БАГ. [Android: внешний URL из найденного сервера](roadmap/android-discovery-external-url.md) — при выборе сервера из LAN discovery `external_url` из `/health` не попадает в `remoteUrl` профиля, поле «Внешний URL» в настройках сервера остаётся пустым
- [x] [Бюджет: «Копировать на следующий месяц» включает тумблер](docs/budget.md) — пункт меню копирует бюджет, включает у него `copy_forward` и перезаписывает уже существующий бюджет следующего месяца вместо `409 ERR_BUDGET_COPY_EXISTS`; ошибки копирования — тостом, а не в форме другой статьи
- [x] **Docs:** [Release notes](docs/release-notes-v1.11.0.md) · [CHANGELOG.md](CHANGELOG.md) · [household.md](docs/household.md) · [multicurrency.md](roadmap/multicurrency.md) · [ui-visual-style.md](docs/ui-visual-style.md) · [budget.md](docs/budget.md) · [android-client-platform.md](docs/android-client-platform.md) · [README.md](README.md)

## v1.11.1

- [x] Android: перехват уведомлений нового приложения «ВБ Банк» (`ru.wildberries.bank`) — пакет добавлен к банку `wbbank` рядом с прежним `ru.wildberries.fintech`
- [x] **Docs:** [Release notes](docs/release-notes-v1.11.1.md) · [CHANGELOG.md](CHANGELOG.md) · [README.md](README.md)

## v1.11.2

- [x] БАГ. Android: перехват Ozon Банка брал «73» вместо «3 073» (разделитель тысяч — узкий неразрывный пробел U+202F); доход WB «Выплата процентов» попадал в описание как «а процентов» — теперь метка операции целиком
- [x] БАГ. Сканер чеков (Web + Android): при запущенной камере кнопка «Остановить» и «Загрузить фото» были неактивны — теперь обе доступны, фото останавливает камеру ([receipt-scanner.md](docs/receipt-scanner.md))
- [x] БАГ. Кредит (Web + Android): бейдж ближайшего платежа считал день по UTC — в часовом поясе восточнее UTC платёж завтрашнего дня показывался как «сегодня» (сдвиг на день у всех кредитов)
- [x] Улучшение UI (Web + Android) — кнопки без яркой заливки (тональные «таблетки», приглушённый тумблер, выбранные вкладки и переключатели), кнопка создания в шапке списков везде «+ Добавить»; заголовки групп везде одного вида — без счётчиков и подсказок; периодические операции разделены на «Активные» и «Неактивные»; убраны лишние подсказки: периодические операции, шаблоны, категории, магазины, теги, правила категорий; в форме бюджета переключатели «Активен» и «Копировать на следующий месяц» в один ряд без подсказки, поля выровнены по сетке; на Android ещё «Черновики», «Банковские уведомления», «Сервер», «Безопасность» ([ui-visual-style.md](docs/ui-visual-style.md))
- [x] **Docs:** [Release notes](docs/release-notes-v1.11.2.md) · [CHANGELOG.md](CHANGELOG.md) · [ui-visual-style.md](docs/ui-visual-style.md) · [android-client-receipts.md](docs/android-client-receipts.md) · [README.md](README.md)

## v1.11.3

- [x] БАГ. Android: распознавание уведомлений — «Возврат» как доход (магазин после суммы); категория и подкатегория черновика по истории того же типа, в том числе по описанию («Выплата процентов»), а не только по магазину из справочника
- [x] Пополнение кредитной карты сверх лимита — перевод на карту любой суммы (`balance` может быть больше `credit_limit`)
- [x] Ошибки API в UI не сырым кодом (`ERR_…`): все коды в `server/locales` и `errors.*`, `formatApiError` не показывает код как текст
- [x] **Docs:** [Release notes](docs/release-notes-v1.11.3.md) · [CHANGELOG.md](CHANGELOG.md) · [ui-credit-cards.md](docs/ui-credit-cards.md) · [api/authentication.md](docs/api/authentication.md) · [ui-toast.md](docs/ui-toast.md) · [android-client-platform.md](docs/android-client-platform.md) · [README.md](README.md)

## v1.11.4

- [x] БАГ. Android: пуш Альфа-Банка «Списание … на N RUR» не распознавался как операция (валюта `RUR` вместо `RUB`)
- [x] БАГ. Android: после добавления операции блок «Последние операции» на главной зависал на «Загрузка…» или пустел при «Нет соединения»
- [x] **Docs:** [Release notes](docs/release-notes-v1.11.4.md) · [CHANGELOG.md](CHANGELOG.md) · [android-client-platform.md](docs/android-client-platform.md) · [ui-api-cache.md](docs/ui-api-cache.md) · [notification-intercept.md](roadmap/notification-intercept.md) · [README.md](README.md)

## v1.11.5

- [x] БАГ. Сканирование чека создавало расход на каждый товар вместо одной операции на итог чека с прикреплённым чеком
- [x] БАГ. Android: пуш Яндекс Банка «Покупка на … RUB. Кешбэк баллами Плюса» не распознавался как операция (кешбэк в тексте глушил покупку)
- [x] БАГ. Веб и Android: длинное название магазина в списке операций раздвигает строку и меню «⋯» — имя и комментарий обрезаются многоточием
- [x] **Docs:** [Release notes](docs/release-notes-v1.11.5.md) · [CHANGELOG.md](CHANGELOG.md) · [receipt-scanner.md](docs/receipt-scanner.md) · [transactions-display.md](docs/transactions-display.md) · [android-client-platform.md](docs/android-client-platform.md) · [README.md](README.md)


## v2.0.0

- [x] Полный переход на PostgreSQL. Бэкапы переведены в фон
- [x] Переписана большая часть Go-движка, изменены наименования сущностей
- [x] Улучшены логи
- [x] Убраны запросы, функционал которых отключён в админке
- [x] Первая настройка после миграции на PostgreSQL: ненастроенный сервер открывает `/setup`, после импорта или восстановления — страница входа
- [x] API `/api/v2`: клиенты, кеш, OpenAPI
- [x] Восстановление из бэкапа (админка и мастер настройки) — фоновая задача и WebSocket; во время restore повторный запуск недоступен, в том числе после обновления страницы
- [x] Docker-сборка и CI на Go 1.27.5, как в `server/go.mod`
- [x] [Цели накопления](roadmap/deposit.md) — счета `deposit`, опциональная цель, проценты, прогресс, напоминания; не входят в общий баланс; с карточки — доход, расход и перевод
- [x] Тесты PostgreSQL: boolean-фикстуры, версия goose, потоковый вывод `make test-server`

## v2.1.0

- [ ] [Улучшение импорта](roadmap/import-improve.md) — универсальный CSV / выгрузки РФ; dedup; связка с правилами и inbox
- [ ] [Бюджет: rollover, прогноз, конверты](roadmap/budget-post-mvp.md) — перенос остатка; прогноз всех ожидаемых расходов в scope; доступно = лимит + перенос − spent; «к распределению» из доходов; статус от лимит+перенос
- [ ] [Будущие обязательства при архивации/удалении счёта](roadmap/account-inactive-future-flows.md) — диалог: rebind на счёт-приёмник (default) или pause; кредиты только rebind; ApplyDue не пишет на inactive
- [ ] [Разбивка операции на несколько счетов](roadmap/transaction-split-accounts.md)
- [ ] [PDF-отчёты](roadmap/savings-reports-import.md) — месячная сводка (server-side)
- [ ] [Синхронизация с выпиской банка](roadmap/bank-sync.md) — РФ: файл выписки → normalize → dedup (не скрейпинг ЛК)

## Общие планы

Без жёсткой версии — по спросу и после очереди minor-релизов выше. Черновик приоритетов: [roadmap-common-plans-priorities.md](bmad_docs/planning-artifacts/roadmap-common-plans-priorities.md).

- [ ] ИИ по фото чека и вложение снимка к операции — не в v1.10; [docs/receipt-scanner.md](docs/receipt-scanner.md#позже-ии-и-вложение-фото)
- [ ] [Двухфакторная аутентификация](roadmap/two-factor-auth.md) — TOTP; для self-host **спорно** (VPN/reverse proxy vs exposed); решение отложено
- [ ] [Webhook](roadmap/webhooks.md) — исходящие события для внешних интеграций
- [ ] [Home Assistant](roadmap/home-assistant.md) — custom component или REST-документация
- [ ] [Эволюция уведомлений](roadmap/notifications-evolution.md) — частота, тихие часы, эскалация, wizard
- [ ] [Открытие приложения через ссылку](roadmap/app-open-links.md) — https **и локальные** (`http` LAN / `:8765`, localhost) при совпадении с профилем сервера в APK; custom scheme для виджетов; единый builder (notify / Telegram)
- [ ] [Внутренняя ссылка в уведомлениях](roadmap/app-open-links.md#cap-6--внутренний-base-когда-external_url-пуст) — fallback вместо текста «настройте внешний URL»; LAN / scheme / опциональный internal base
- [ ] Приложение для часов Zepp

## На подумать

- [ ] [Крипта](roadmap/crypto.md) — пока **не вводим**; блок для обсуждения
- [ ] [Инвестиции](roadmap/investments.md) — акции/ETF/портфель; отдельный большой модуль, не в ближайших релизах

Указатель по обогащению операций (сроки в отдельных файлах): [transaction-enrichment.md](roadmap/transaction-enrichment.md).

