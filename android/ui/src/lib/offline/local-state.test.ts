import { describe, expect, it } from 'vitest';
import type { Dashboard, WalletBalanceSummary } from '$lib/api/client';
import { applyOutboxToDashboard } from './local-state';

function wallet(
	partial: Pick<WalletBalanceSummary, 'id' | 'type' | 'balance' | 'forecast_balance'>
): WalletBalanceSummary {
	return {
		name: partial.id,
		balance_display: String(partial.balance),
		forecast_display: String(partial.forecast_balance),
		has_future_this_month: false,
		is_primary: false,
		...partial
	};
}

describe('applyOutboxToDashboard', () => {
	it('keeps deposits out of the home total', () => {
		const dashboard: Dashboard = {
			total_balance: 200,
			total_forecast: 200,
			wallets: [
				wallet({ id: 'bank', type: 'bank', balance: 200, forecast_balance: 200 }),
				wallet({ id: 'card', type: 'credit_card', balance: 50, forecast_balance: 50 }),
				wallet({ id: 'dep', type: 'deposit', balance: 500, forecast_balance: 500 })
			],
			recent_transactions: [],
			debts_summary: {
				i_owe: 0,
				owed_to_me: 0,
				overdue_i_owe: 0,
				overdue_owed_to_me: 0,
				active_count: 0
			}
		};
		const next = applyOutboxToDashboard(dashboard, 'UTC');
		expect(next.total_balance).toBe(200);
		expect(next.total_forecast).toBe(200);
	});
});
