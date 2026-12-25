package ru.kai_zer.buhgalter.widgets;

import android.content.Context;
import android.view.View;
import android.widget.RemoteViews;

import org.json.JSONArray;
import org.json.JSONObject;

import ru.kai_zer.buhgalter.R;

final class WidgetViews {
    private WidgetViews() {}

    static boolean needLogin(Context context) {
        return !WidgetSnapshotStore.hasAuth(context);
    }

    static boolean amountsHidden(Context context) {
        return WidgetSnapshotStore.isLockEnabled(context);
    }

    static void bindQuickActions(Context context, RemoteViews views) {
        views.setOnClickPendingIntent(
                R.id.widget_action_expense, WidgetDeepLinks.open(context, 101, "/transactions/new?type=expense"));
        views.setOnClickPendingIntent(
                R.id.widget_action_income, WidgetDeepLinks.open(context, 102, "/transactions/new?type=income"));
        views.setOnClickPendingIntent(
                R.id.widget_action_transfer, WidgetDeepLinks.open(context, 103, "/transfers/new"));
    }

    static void bindBalance(Context context, RemoteViews views) {
        views.setOnClickPendingIntent(R.id.widget_root, WidgetDeepLinks.open(context, 201, "/wallets"));
        views.setTextViewText(R.id.widget_title, context.getString(R.string.widget_balance_title));
        if (needLogin(context)) {
            views.setViewVisibility(R.id.widget_status, View.VISIBLE);
            views.setViewVisibility(R.id.widget_funds_rows, View.GONE);
            views.setTextViewText(R.id.widget_status, context.getString(R.string.widget_need_login));
            return;
        }
        views.setViewVisibility(R.id.widget_status, View.GONE);
        views.setViewVisibility(R.id.widget_funds_rows, View.VISIBLE);
        if (amountsHidden(context)) {
            String hidden = context.getString(R.string.widget_amount_hidden);
            views.setTextViewText(R.id.widget_cash_amount, hidden);
            views.setTextViewText(R.id.widget_bank_amount, hidden);
            views.setTextViewText(R.id.widget_credit_amount, hidden);
            views.setViewVisibility(R.id.widget_other_currencies, View.GONE);
            return;
        }
        JSONObject snap = WidgetSnapshotStore.getSnapshot(context);
        if (snap == null) {
            views.setViewVisibility(R.id.widget_status, View.VISIBLE);
            views.setViewVisibility(R.id.widget_funds_rows, View.GONE);
            views.setTextViewText(R.id.widget_status, context.getString(R.string.widget_need_login));
            return;
        }
        views.setTextViewText(R.id.widget_cash_amount, snap.optString("cash_display", "—"));
        views.setTextViewText(R.id.widget_bank_amount, snap.optString("bank_display", "—"));
        views.setTextViewText(R.id.widget_credit_amount, snap.optString("credit_funds_display", "—"));
        String other = snap.optString("other_currencies_display", "");
        if (other.isEmpty() || "null".equals(other)) {
            views.setViewVisibility(R.id.widget_other_currencies, View.GONE);
        } else {
            views.setViewVisibility(R.id.widget_other_currencies, View.VISIBLE);
            views.setTextViewText(R.id.widget_other_currencies, other);
        }
    }

    static void bindBudget(Context context, RemoteViews views) {
        views.setOnClickPendingIntent(R.id.widget_root, WidgetDeepLinks.open(context, 301, "/budget"));
        views.setTextViewText(R.id.widget_title, context.getString(R.string.widget_budget_title));
        if (needLogin(context)) {
            views.setTextViewText(R.id.widget_primary, context.getString(R.string.widget_need_login));
            views.setViewVisibility(R.id.widget_secondary, View.GONE);
            views.setViewVisibility(R.id.widget_progress, View.GONE);
            return;
        }
        if (amountsHidden(context)) {
            views.setTextViewText(R.id.widget_primary, context.getString(R.string.widget_locked));
            views.setViewVisibility(R.id.widget_secondary, View.GONE);
            views.setViewVisibility(R.id.widget_progress, View.GONE);
            return;
        }
        JSONObject snap = WidgetSnapshotStore.getSnapshot(context);
        JSONObject budget = snap != null ? snap.optJSONObject("budget") : null;
        if (budget == null) {
            views.setTextViewText(R.id.widget_primary, context.getString(R.string.widget_budget_empty));
            views.setViewVisibility(R.id.widget_secondary, View.GONE);
            views.setViewVisibility(R.id.widget_progress, View.GONE);
            return;
        }
        views.setTextViewText(R.id.widget_primary, budget.optString("name", ""));
        views.setViewVisibility(R.id.widget_secondary, View.VISIBLE);
        views.setTextViewText(
                R.id.widget_secondary,
                budget.optString("spent_display", "") + " / " + budget.optString("planned_display", ""));
        views.setViewVisibility(R.id.widget_progress, View.VISIBLE);
        int pct = Math.max(0, Math.min(100, budget.optInt("percent", 0)));
        views.setProgressBar(R.id.widget_progress, 100, pct, false);
    }

    static void bindUpcoming(Context context, RemoteViews views) {
        views.setOnClickPendingIntent(R.id.widget_root, WidgetDeepLinks.open(context, 401, "/"));
        views.setTextViewText(R.id.widget_title, context.getString(R.string.widget_upcoming_title));
        int[] rowIds = {
            R.id.widget_row1, R.id.widget_row2, R.id.widget_row3, R.id.widget_row4, R.id.widget_row5
        };
        int[] titleIds = {
            R.id.widget_row1_title,
            R.id.widget_row2_title,
            R.id.widget_row3_title,
            R.id.widget_row4_title,
            R.id.widget_row5_title
        };
        int[] amountIds = {
            R.id.widget_row1_amount,
            R.id.widget_row2_amount,
            R.id.widget_row3_amount,
            R.id.widget_row4_amount,
            R.id.widget_row5_amount
        };
        for (int rowId : rowIds) views.setViewVisibility(rowId, View.GONE);

        if (needLogin(context)) {
            views.setViewVisibility(R.id.widget_empty, View.VISIBLE);
            views.setTextViewText(R.id.widget_empty, context.getString(R.string.widget_need_login));
            return;
        }
        JSONObject snap = WidgetSnapshotStore.getSnapshot(context);
        JSONArray upcoming = snap != null ? snap.optJSONArray("upcoming") : null;
        if (upcoming == null || upcoming.length() == 0) {
            views.setViewVisibility(R.id.widget_empty, View.VISIBLE);
            views.setTextViewText(R.id.widget_empty, context.getString(R.string.widget_upcoming_empty));
            return;
        }
        views.setViewVisibility(R.id.widget_empty, View.GONE);
        boolean hide = amountsHidden(context);
        int n = Math.min(5, upcoming.length());
        for (int i = 0; i < n; i++) {
            JSONObject item = upcoming.optJSONObject(i);
            if (item == null) continue;
            views.setViewVisibility(rowIds[i], View.VISIBLE);
            String date = item.optString("date", "");
            if (date.length() >= 10) date = date.substring(0, 10);
            views.setTextViewText(titleIds[i], date + " · " + item.optString("title", ""));
            views.setTextViewText(
                    amountIds[i], hide ? context.getString(R.string.widget_amount_hidden) : item.optString("amount_display", ""));
            String route = item.optString("route", "/");
            views.setOnClickPendingIntent(rowIds[i], WidgetDeepLinks.open(context, 410 + i, route));
        }
    }

    static void bindWallet(Context context, RemoteViews views, int appWidgetId) {
        String walletId = AccountWidgetPrefs.getWalletId(context, appWidgetId);
        views.setTextViewText(R.id.widget_title, context.getString(R.string.widget_wallet_title));
        if (needLogin(context)) {
            views.setTextViewText(R.id.widget_primary, context.getString(R.string.widget_need_login));
            views.setOnClickPendingIntent(R.id.widget_root, WidgetDeepLinks.open(context, 500 + appWidgetId, "/"));
            return;
        }
        JSONObject snap = WidgetSnapshotStore.getSnapshot(context);
        JSONObject wallet = findWallet(snap, walletId);
        if (wallet == null) {
            views.setTextViewText(R.id.widget_primary, context.getString(R.string.widget_wallet_pick));
            views.setOnClickPendingIntent(R.id.widget_root, WidgetDeepLinks.open(context, 500 + appWidgetId, "/wallets"));
            return;
        }
        views.setTextViewText(R.id.widget_title, wallet.optString("name", ""));
        if (amountsHidden(context)) {
            views.setTextViewText(R.id.widget_primary, context.getString(R.string.widget_locked));
        } else {
            views.setTextViewText(R.id.widget_primary, wallet.optString("balance_display", "—"));
        }
        views.setOnClickPendingIntent(
                R.id.widget_root,
                WidgetDeepLinks.open(context, 500 + appWidgetId, "/wallets/" + wallet.optString("id")));
    }

    private static JSONObject findWallet(JSONObject snap, String walletId) {
        if (snap == null) return null;
        JSONArray wallets = snap.optJSONArray("wallets");
        if (wallets == null || wallets.length() == 0) return null;
        if (walletId != null && !walletId.isEmpty()) {
            for (int i = 0; i < wallets.length(); i++) {
                JSONObject a = wallets.optJSONObject(i);
                if (a != null && walletId.equals(a.optString("id"))) return a;
            }
        }
        for (int i = 0; i < wallets.length(); i++) {
            JSONObject a = wallets.optJSONObject(i);
            if (a != null && a.optBoolean("is_primary", false)) return a;
        }
        return wallets.optJSONObject(0);
    }
}
