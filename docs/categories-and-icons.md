# Категории, подкатегории и иконки

Справочник доходов и расходов: CRUD на странице **Категории** (`/categories`, пункт основного меню).  
Иконки общие для категорий и подкатегорий — один каталог, один picker.

## Модель данных

| Таблица | Поле | Тип | Описание |
|---------|------|-----|----------|
| `categories` | `icon` | `TEXT` | ID иконки из каталога, по умолчанию `default` |
| `categories` | `type` | `income` \| `expense` | Тип категории |
| `categories` | `sort_order` | `INTEGER` | Порядок в списке (ручная сортировка в UI) |
| `categories` | `is_primary` | `INTEGER` | `1` — главная категория для типа (`007_categories.sql`) |
| `categories` | `is_system` | `INTEGER` | `1` — системная категория, нельзя менять/удалять (`007_categories.sql`) |
| `subcategories` | `icon` | `TEXT` | ID иконки; без `icon` в API — иконка родителя (`008_subcategories.sql`) |
| `subcategories` | `category_id` | `TEXT` | Родительская категория |
| `subcategories` | `sort_order` | `INTEGER` | Порядок в списке (`008_subcategories.sql`) |

Подкатегория наследует **тип** от родителя (отдельного поля `type` нет). В UI picker фильтрует иконки по вкладке «Расходы» / «Доходы».

Пример: категория **Маркетплейсы** (`expense`, иконка `default` или `delivery`) → подкатегории **Ozon** (`ozon`), **Wildberries** (`wildberries`), **Яндекс Маркет** (`yandex-market`).

ER-диаграмма: [data-model.md](data-model.md).

## API

Префикс `/api/v2/`, авторизация — cookie `session`.

### Категории

| Метод | Путь | Тело |
|-------|------|------|
| GET | `/categories?type=income\|expense` | — |
| POST | `/categories` | `{ "name", "type", "icon", "sort_order"? }` — без `sort_order` → в конец списка |
| PUT | `/categories/order` | `{ "type", "ids": ["id", …] }` — сохранить ручной порядок |
| PUT | `/categories/{id}` | `{ "name", "icon", "sort_order"? }` |
| POST | `/categories/{id}/primary` | — — назначить главной для типа |
| DELETE | `/categories/{id}` | — |

Ответ категории: `id`, `name`, `type`, `icon`, `sort_order`, `is_primary`, `is_system`, `subcategory_count`, `created_at`.

**Системные категории** (`is_system: true`). Исключение: у «Подписки» в БД есть подкатегории, но `POST/PUT/DELETE` подкатегорий через API категорий → 403; управление — только через [подписки](subscriptions.md):


| Название | Тип | Иконка | Назначение |
|----------|-----|--------|------------|
| Долги | income, expense | `loan` | Операции по долгам |
| Кредиты | income, expense | `loan` | Доход при выдаче кредита / расход по платежам. В форме расхода категория доступна: вместо подкатегорий — список активных кредитов ([credit-payment-link.md](../roadmap/credit-payment-link.md)) |
| Комиссия | expense | `percent` | Комиссия за перевод между счетами (v1.1) |
| Перевод | expense | `transfer` | Переводы между своими счетами (`POST /transfers`) |
| Подписки | expense | `subscription` | Расходы по подпискам; подкатегории создаёт только движок подписок (не через API категорий). Если у пользователя уже была категория «Подписки», при backfill/ensure она переименовывается в «Подписки (старые)» (при коллизии — «Подписки (старые) 2» …), и создаётся новая системная |

**Дефолтные пользовательские категории** (expense, seed при регистрации): Транспорт, Магазины, Связь, Здоровье, Разное, **Переводы** (`default`) — для ручных операций, связанных с переводами третьим лицам; не путать с системной «Перевод».

Seed при создании пользователя + backfill при старте БД (`category_seed.EnsureSystemCategories`, `EnsureTransferCategory`). При backfill операции в старой пользовательской «Перевод» с `type != transfer` переносятся в «Переводы»; подкатегории «Перевод» переносятся в «Переводы» (при коллизии имён — merge). `PUT` / `DELETE` системной категории → `403 Forbidden`; `POST /categories/{id}/subcategories` → `403 Forbidden`; `POST /categories/{id}/primary` → `403 Forbidden`. В UI категорий — только просмотр системных (кроме «Подписки»), без раскрытия чужих системных подкатегорий.

**Порядок:** список в API — пользовательские категории, затем системные (по `sort_order`, `name`). При `PUT /categories/order` системные всегда остаются в конце списка (клиент передаёт только id пользовательских категорий).

**Главная категория:** не более одной с `is_primary: true` на пользователя и тип; системные категории главными быть не могут. Новые пользовательские категории получают `sort_order = max + 1` среди пользовательских.

### Подкатегории

| Метод | Путь | Тело |
|-------|------|------|
| GET | `/categories/{id}/subcategories` | — |
| POST | `/categories/{id}/subcategories` | `{ "name", "icon"? }` — без `icon` → иконка **родительской категории** |
| PUT | `/categories/{id}/subcategories/order` | `{ "ids": ["id", …] }` — порядок подкатегорий |
| PUT | `/subcategories/{id}` | `{ "name", "icon"? }` — пустой `icon` сохраняет текущий |
| DELETE | `/subcategories/{id}` | — |

Ответ подкатегории: `id`, `category_id`, `name`, `icon`, `created_at`.

Бэкенд **не валидирует** ID иконки по whitelist — хранится произвольная строка; клиент предлагает только известные ID из каталога.

OpenAPI: [api/openapi.yaml](api/openapi.yaml).

## Каталог иконок

Источник правды: [`data/category_icons.json`](../data/category_icons.json).

```json
{
  "quick": {
    "expense": ["transport", "groceries", "food", "wildberries", "ozon", "yandex-market", "default"],
    "income": ["salary", "sale", "avito", "freelance", "rental-income", "bonus", "default"]
  },
  "icons": [
    {
      "id": "transport",
      "emoji": "🚌",
      "kind": "expense",
      "name": "Транспорт",
      "tags": ["транспорт", "автобус"]
    }
  ]
}
```

| Поле | Значение |
|------|----------|
| `kind` | `expense` — только расходы; `income` — только доходы; `both` — в обеих вкладках |
| `name` | Подпись по умолчанию для авто-имени; для `default` на расходах — «Разное», на доходах — «Прочие доходы» |
| `emoji` | Символ для SVG-заглушки |
| `official_logo` | `true` — SVG из `data/category_icons/{id}.svg` |
| `bank_logo` | `true` или id файла — SVG из `data/banks/{id}.svg` (запасной путь) |
| `brand` | Цветная заглушка с текстом (устарело для брендов с `official_logo`) |

Сгенерированные файлы: `web/static/icons/categories/{id}.svg` и `android/ui/static/icons/categories/{id}.svg`  
URL в UI: `/icons/categories/{id}.svg` (`categoryIconUrl` в `web/src/lib/finance.ts` / `android/ui/src/lib/finance.ts`).

### Официальные логотипы (маркетплейсы, подписки, магазины)

| Группа | ID (примеры) | Источник |
|--------|--------------|----------|
| Маркетплейсы | `wildberries`, `ozon`, `yandex-market`, `avito` | apple-touch / favicon |
| Подписки / стриминг | `yandex-plus`, `spotify`, `netflix`, `telegram`, `chatgpt`, … | favicon через `favicon.yandex.net` |
| Магазины / доставка | `pyaterochka`, `magnit`, `perekrestok`, `gazprom-bonus`, `samokat`, `yandex-lavka`, `mvideo`, `dns`, … | favicon через `favicon.yandex.net` |
| Лояльность | `gazprom-bonus`, `sberprime` | favicon сервиса |
| Банки | `tinkoff`, `sberbank`, `vtb`, `alfabank`, `yandex-bank`, … | apple-touch / favicon (как у подписок) |

Полный список URL — [`scripts/download_marketplace_logos.py`](../scripts/download_marketplace_logos.py).  
Файлы-источники после `make download-marketplace-logos`: `data/category_icons/{id}.svg` (каталог в `.gitignore`; в git — сгенерированные SVG в `web/static` / `android/ui/static`).

Поиск в picker — по `id`, `name` и `tags` (удобны запросы вроде «т-банк», «тинькофф», «альфа», «подписка»).

### Команды Make

| Команда | Назначение |
|---------|------------|
| `make download-marketplace-logos` | Скачать официальные логотипы маркетплейсов, подписок, магазинов и банков |
| `make generate-category-icons` | Собрать все SVG в `web/static/icons/categories/` |

Редактирование каталога:

1. Изменить [`scripts/build_category_icons_json.py`](../scripts/build_category_icons_json.py) (иконки, `kind`, `name`, quick-ряды).
2. `python3 scripts/build_category_icons_json.py` → обновит `data/category_icons.json`.
3. Для маркетплейсов при смене URL: `make download-marketplace-logos`.
4. `make generate-category-icons`.

### Git и CI

- [`data/category_icons.json`](../data/category_icons.json) **отслеживается в git** — в [`.gitignore`](../.gitignore) для `data/*` есть исключение `!/data/category_icons.json`, чтобы сборка и CI не зависели от локального прогона скрипта.
- В **CI** (job `build` в [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)) перед `make build` выполняется `python3 scripts/build_category_icons_json.py` — каталог всегда согласован со скриптом на runner.
- После правки [`scripts/build_category_icons_json.py`](../scripts/build_category_icons_json.py) закоммитьте обновлённый JSON вместе с изменениями скрипта.

Логотипы банков — отдельно: `data/banks_ru.json`, `make download-bank-logos` (см. [README](../README.md#содержание)).

## Поведение UI

Страница: `web/src/routes/categories/+page.svelte` (Android: `android/ui` → `/categories`).  
Компонент списка: `CategoriesTab.svelte`.  
Picker: `CategoryIconPicker.svelte`. Диалог подкатегории: `SubcategoryFormDialog.svelte`.

| Поведение | Описание |
|-----------|----------|
| Вкладки | `?type=income` в URL сохраняется при обновлении страницы |
| Фильтр иконок | Быстрый ряд (7 шт.) и попап «Ещё» — только иконки с подходящим `kind` |
| Быстрый ряд | Иконка из «Ещё» встаёт **на 1 место**, последняя из дефолтного quick-ряда скрывается; повторный выбор из «Ещё» заменяет первую; клик по иконке в быстром ряду сбрасывает закрепление. Текущее значение вне quick (редактирование) тоже показывается первым |
| Варианты picker | `variant="quick"` (по умолчанию) — ряд + «Ещё»; `variant="button"` — только текущая иконка, по клику открывает каталог (форма подкатегории) |
| Авто-имя | Подставляется только пока поле имени **пустое** или совпадает с последним авто-именем. Сначала ввели название вручную — смена иконки **не трогает** текст; очистка поля снова включает автоподстановку |
| Редактирование категории | Inline в строке, кнопки «Отмена» / «Сохранить» справа; `lockName={true}` — смена иконки не перезаписывает имя |
| Список категорий | Две группы с заголовком и подсказкой: «Мои категории · N» и «Системные»; в каждой — одна карточка со строками через разделитель. Строка: ⠿ + иконка + имя (+ бейдж «Главная») + строка «N подкатегорий» (`subcategory_count`, после загрузки — длина списка) + шеврон + меню «⋯» |
| Подкатегории — раскрытие | Клик по строке (одна кнопка, шеврон справа поворачивается); список подгружается лениво (`GET …/subcategories`) |
| Подкатегории — список | Под категорией с отступом и линией слева. Строка: ⠿ + иконка + имя + меню; пустой список — «Подкатегорий пока нет»; внизу пунктирная кнопка «+ Добавить подкатегорию» (без inline quick-add) |
| Подкатегории — создание / правка | `SubcategoryFormDialog` (`ModalShell`): имя + picker `variant="button"`; дефолт иконки при создании — иконка родителя; Esc / Отмена без сохранения |
| Иконка категории | Декоративная, не кликабельна (без `btn-icon`) |
| Подкатегории — состояние | Обновления `subs` и `expanded` через пересоздание объекта (`{ ...obj, [id]: … }`) — требование реактивности Svelte 5 |
| Сортировка | Перетаскивание за **⠿** (`web/src/lib/drag-reorder.ts`, `ReorderDragGhost.svelte`): ghost **следует за курсором** с **той же шириной**, что у строки (фиксированные `width`/`height`); атрибут `data-drag-row` на всей строке; линия вставки (`inset` box-shadow цвета `--primary`) сверху целевой строки |
| Главная категория | Бейдж «Главная» у названия; «Сделать главной» — в меню «⋯» (`POST /categories/{id}/primary`); одна на вкладку; дефолт в форме операции |
| Enter | В диалоге подкатегории — сохранить |
| Удаление | `$lib/confirm` + i18n (`categories.confirm.delete`, `categories.confirm.deleteSub`) |

Логика авто-имени в picker: внутренние флаги `nameLocked` и `lastAutoName`; отличие текущего имени от `lastAutoName` трактуется как ручной ввод.

Дефолтные категории при регистрации: `server/internal/category_seed/defaults.go` (без подкатегорий).

**Правила категорий** (category→wallet, text→category, inbox) — [category-rules.md](category-rules.md); спека — [category-rules-inbox.md](../roadmap/category-rules-inbox.md). Не путать с разовым маппингом при файловом импорте.

## Файлы (шпаргалка)

| Путь | Назначение |
|------|------------|
| `data/category_icons.json` | каталог ID, kind, name, tags |
| `web/static/icons/categories/` | SVG для web |
| `android/ui/static/icons/categories/` | SVG для Android UI |
| `web/src/lib/category-icons.ts` | фильтрация по kind, quick-ряды |
| `web/src/lib/components/CategoryIconPicker.svelte` | picker с авто-именем (`quick` / `button`) |
| `web/src/lib/components/SubcategoryFormDialog.svelte` | попап создания/правки подкатегории |
| `web/src/lib/settings/CategoriesTab.svelte` | вкладка настроек категорий |
| `web/src/routes/categories/+page.svelte` | страница категорий |
| `server/queries/categories.sql` | sqlc-запросы |
