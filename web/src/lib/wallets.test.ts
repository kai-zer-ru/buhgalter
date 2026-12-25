import { describe, expect, it } from 'vitest';
import type { Wallet } from '$lib/api/client';
import {
	canSetAsPrimary,
	defaultWalletId,
	formatWalletInitialBalanceForEdit,
	sortWalletsForSelect
} from './wallets';

function wallet(
	id: string,
	name: string,
	isPrimary = false,
	type: Wallet['type'] = 'cash'
): Wallet {
	return {
		id,
		name,
		type,
		bank_id: null,
		initial_balance: 0,
		balance: 0,
		balance_display: '0.00',
		status: 'active',
		is_primary: isPrimary,
		created_at: '2026-01-01T00:00:00Z',
		updated_at: '2026-01-01T00:00:00Z'
	};
}

describe('formatWalletInitialBalanceForEdit', () => {
	it('uses stored initial balance, not current balance', () => {
		expect(formatWalletInitialBalanceForEdit(100_000)).toBe('1 000.00');
		expect(formatWalletInitialBalanceForEdit(0)).toBe('');
	});
});

describe('defaultWalletId', () => {
	const wallets = [wallet('cash', 'Наличные'), wallet('bank', 'Яндекс', true)];

	it('returns explicit wallet when provided', () => {
		expect(defaultWalletId(wallets, 'cash')).toBe('cash');
	});

	it('falls back to primary when explicit id is empty', () => {
		expect(defaultWalletId(wallets, '')).toBe('bank');
	});

	it('falls back to first wallet when no primary', () => {
		const list = [wallet('a', 'A'), wallet('b', 'B')];
		expect(defaultWalletId(list, '')).toBe('a');
	});
});

describe('sortWalletsForSelect', () => {
	it('matches home/wallets order: cash, bank (primary first within type), then credit cards', () => {
		const list = [
			wallet('bank-other', 'Другой банк', false, 'bank'),
			wallet('card', 'Карта', false, 'credit_card'),
			wallet('dep', 'Вклад', false, 'deposit'),
			wallet('cash', 'Наличные', false, 'cash'),
			wallet('bank', 'Яндекс', true, 'bank')
		];
		expect(sortWalletsForSelect(list).map((a) => a.id)).toEqual([
			'cash',
			'bank',
			'bank-other',
			'card',
			'dep'
		]);
	});
});

describe('canSetAsPrimary', () => {
	it('allows active cash/bank that is not already primary', () => {
		expect(canSetAsPrimary(wallet('a', 'Cash'))).toBe(true);
		expect(canSetAsPrimary(wallet('b', 'Bank', true))).toBe(false);
		expect(canSetAsPrimary({ ...wallet('c', 'Card'), type: 'credit_card' })).toBe(false);
		expect(canSetAsPrimary({ ...wallet('d', 'Family'), scope: 'family' })).toBe(false);
		expect(canSetAsPrimary({ ...wallet('e', 'Вклад'), type: 'deposit' })).toBe(false);
	});
});
