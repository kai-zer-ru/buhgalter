package ru.kai_zer.buhgalter.widgets;

import android.content.Context;
import android.content.SharedPreferences;

public final class AccountWidgetPrefs {
    private static final String PREFS = "buhgalter_wallet_widget";

    private AccountWidgetPrefs() {}

    private static SharedPreferences prefs(Context context) {
        return context.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
    }

    public static void setWalletId(Context context, int appWidgetId, String walletId) {
        prefs(context).edit().putString("account_" + appWidgetId, walletId).apply();
    }

    public static String getWalletId(Context context, int appWidgetId) {
        return prefs(context).getString("account_" + appWidgetId, "");
    }

    public static void delete(Context context, int appWidgetId) {
        prefs(context).edit().remove("account_" + appWidgetId).apply();
    }
}
