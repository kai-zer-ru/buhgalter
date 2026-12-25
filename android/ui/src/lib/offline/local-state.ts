import type { Wallet, WalletBalanceSummary, CreditCardsSummary, Dashboard } from '$lib/api/client';
import { fromCents } from '$lib/money';
import { isCreditCard } from '$lib/credit-card';
import { applyWalletDeltas, computeOutboxWalletDeltas } from '$lib/offline/balance-overlay';

function adjustBalanceSummary(
	acc: WalletBalanceSummary,
	deltas: ReturnType<typeof computeOutboxWalletDeltas>
): WalletBalanceSummary {
	const next = applyWalletDeltas(acc.balance, acc.forecast_balance, acc.id, deltas);
	return {
		...acc,
		balance: next.balance,
		balance_display: fromCents(next.balance),
		forecast_balance: next.forecast,
		forecast_display: fromCents(next.forecast)
	};
}

function creditCardsSummaryFromWallets(wallets: WalletBalanceSummary[]): CreditCardsSummary | null {
	let count = 0;
	let totalBal = 0;
	let totalForecast = 0;
	let totalLimit = 0;
	for (const acc of wallets) {
		if (!isCreditCard(acc)) continue;
		count++;
		totalBal += acc.balance;
		totalForecast += acc.forecast_balance;
		if (acc.credit_limit != null) totalLimit += acc.credit_limit;
	}
	if (count === 0) return null;
	return {
		count,
		total_balance: totalBal,
		total_forecast: totalForecast,
		total_limit: totalLimit,
		total_balance_display: fromCents(totalBal),
		total_forecast_display: fromCents(totalForecast),
		total_limit_display: fromCents(totalLimit)
	};
}

export function applyOutboxToDashboard(dashboard: Dashboard, tz: string): Dashboard {
	const deltas = computeOutboxWalletDeltas(tz);
	const wallets = dashboard.wallets.map((acc) => adjustBalanceSummary(acc, deltas));
	let totalBalance = 0;
	let totalForecast = 0;
	for (const acc of wallets) {
		if (isCreditCard(acc) || acc.type === 'deposit') continue;
		totalBalance += acc.balance;
		totalForecast += acc.forecast_balance;
	}
	return {
		...dashboard,
		wallets,
		total_balance: totalBalance,
		total_forecast: totalForecast,
		credit_cards_summary: creditCardsSummaryFromWallets(wallets)
	};
}

export function applyOutboxToWalletBalance(
	summary: WalletBalanceSummary,
	tz: string
): WalletBalanceSummary {
	return adjustBalanceSummary(summary, computeOutboxWalletDeltas(tz));
}

export function applyOutboxToWallet(wallet: Wallet, tz: string): Wallet {
	const deltas = computeOutboxWalletDeltas(tz);
	const next = applyWalletDeltas(wallet.balance, wallet.balance, wallet.id, deltas);
	return {
		...wallet,
		balance: next.balance,
		balance_display: fromCents(next.balance)
	};
}

/**
 * Hook for part 2: shared ledger snapshots. Part 1 has no separate ledger cache;
 * outbox overlay is derived from the outbox store.
 */
export function resetLedgerLocalState(): void {}

export function applyOutboxToWallets(wallets: Wallet[], tz: string): Wallet[] {
	const deltas = computeOutboxWalletDeltas(tz);
	return wallets.map((acc) => {
		const next = applyWalletDeltas(acc.balance, acc.balance, acc.id, deltas);
		return {
			...acc,
			balance: next.balance,
			balance_display: fromCents(next.balance)
		};
	});
}
