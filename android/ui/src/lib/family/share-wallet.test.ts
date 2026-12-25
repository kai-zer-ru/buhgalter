import { describe, expect, it } from 'vitest';
import type { Wallet } from '$lib/api/client';
import { formatShareLinkedLines } from './share-wallet';

function wallet(id: string, name: string): Wallet {
	return {
		id,
		name,
		type: 'bank',
		bank_id: null,
		initial_balance: 0,
		balance: 0,
		balance_display: '0.00',
		status: 'active',
		is_primary: false,
		created_at: '2026-01-01T00:00:00Z',
		updated_at: '2026-01-01T00:00:00Z'
	};
}

describe('formatShareLinkedLines', () => {
	it('formats payment and auto-topup links with names from the list', () => {
		const current = wallet('card', 'Карта');
		const lines = formatShareLinkedLines(
			current,
			[
				{ kind: 'payment_wallet', id: 'debit' },
				{ kind: 'auto_topup_source', id: 'src' }
			],
			[current, wallet('debit', 'Дебет'), wallet('src', 'Нал')],
			(key, opts) => `${key}:${opts?.values?.from ?? ''}->${opts?.values?.to ?? ''}`
		);
		expect(lines).toEqual([
			'wallets.share.linked.payment:Карта->Дебет',
			'wallets.share.linked.autoTopup:Карта->Нал'
		]);
	});
});
