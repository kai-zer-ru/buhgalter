# UI — автопополнение счёта

Связанные документы: [balance-maintenance.md](balance-maintenance.md), [ui-dialogs.md](ui-dialogs.md), [ui-row-actions.md](ui-row-actions.md), [ui-toast.md](ui-toast.md).

---

## Доступность

Только для активных счетов `type = bank`. Для `cash` и `credit_card` пункт меню и индикатор **не показываются**.

---

## Индикатор на главной

В карточке счёта (`+page.svelte`), под балансом:

- `Автопополнение: {имя счёта списания}` — включено (имя счёта-источника);
- при выключенном автопополнении строка **не показывается**.

---

## Меню счёта

Пункт **«Автопополнение»** в `RowActionsMenu` на `/wallets` и `/wallets/[id]`.

---

## Диалог

`$lib/components/WalletAutoTopupDialog.svelte`

| Элемент | Поведение |
|---------|-----------|
| `ToggleSwitch` | главный переключатель |
| Счёт списания | `Select` — только `bank`, без текущего |
| Сумма порога / поддержания | `MoneyInput` |
| Сохранить | `PUT /wallets/{id}` |

Счёт по умолчанию в селекте: основной `bank`, иначе первый активный `bank`.

---

## i18n

Ключи `wallets.autoTopup.*` в `ru.json` / `en.json`.
