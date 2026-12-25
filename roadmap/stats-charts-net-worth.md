# Графики /stats и нетто-капитал

Реализовано в **v1.8.0** ([ROADMAP](../ROADMAP.md#v180), [release notes](../docs/release-notes-v1.8.0.md)). До релиза на `/stats` были только таблицы cashflow (`summary`, `by-category`, `by-period`).

Связано: [docs/ui-stats.md](../docs/ui-stats.md), [ui-credit-cards.md](../docs/ui-credit-cards.md).

## Разделение клиентов

| Что | Web | Android |
|-----|-----|---------|
| `GET /stats/net-worth` | да | да |
| Блок нетто: текущее значение, assets/liabilities, ряд по месяцам | да | да (карточка + список) |
| Интерактивные графики (line / bars / donut) | **да** | **нет** |
| Cashflow-графики поверх `by-period` / `by-category` | **да** | нет (таблицы как сейчас) |

---

## Нетто-капитал

**Net worth** на дату `as_of` — активы минус обязательства (не «доход − расход за период»):

```
assets      = Σ balance(cash|bank)
            + Σ долги «мне должны» (owed_to_me)
liabilities = Σ долги «я должен» (i_owe)
            + Σ credits.remaining_amount (активные кредиты)
            + Σ max(0, credit_limit − balance) по credit_card
net_worth   = assets − liabilities
```

После реализации накоплений ([deposit.md](deposit.md), v2.0.0) в активы добавляется `Σ balance(deposit)` отдельным слагаемым. В общий баланс на главной `deposit` по-прежнему не входит.

Задолженность по кредитке — использованный лимит: `max(0, limit − balance)` ([ui-credit-cards.md](../docs/ui-credit-cards.md)).

Истории снапшотов в БД нет: точка на дату пересчитывается из операций (`ComputeAllAsOf` и аналоги для долгов/кредитов).

```mermaid
flowchart LR
  CashBank[cash_bank_balances] --> Assets
  OwedToMe[owed_to_me] --> Assets
  IOwe[i_owe] --> Liab[liabilities]
  Credits[credit_remaining] --> Liab
  CC[credit_card_debt] --> Liab
  Assets --> NW[net_worth]
  Liab --> NW
```

---

## API

`GET /api/v2/stats/net-worth?from=&to=&group_by=month` — серия точек (конец месяца в TZ пользователя): `net_worth`, `assets`, `liabilities` и слагаемые (`cash_bank`, `owed_to_me`, `i_owe`, `credits_remaining`, `credit_cards_debt`) в копейках + `_display`.

---

## UI

**Web `/stats`:** под сводкой — line chart нетто, bar доходы/расходы (`by-period`), donut расходов по категориям; таблицы ниже сохранить. Библиотека: Chart.js.

**Android stats:** текущий нетто + расшифровка + список по месяцам **без** графиков.

---

## Вне scope

- Графики на Android; дневная/недельная сетка нетто; снапшоты в БД; прогноз вперёд; мультивалютный пересчёт ([multicurrency.md](multicurrency.md)).
