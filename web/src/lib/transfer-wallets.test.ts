import { describe, expect, it } from 'vitest';
import type { Wallet } from '$lib/api/client';
import {
	defaultTransferWalletId,
	pickOtherWalletId,
	transferWalletOptions
} from './transfer-wallets';

function wallet(id: string, name: string, isPrimary = false): Wallet {
	return {
		id,
		name,
		type: 'cash',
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

function cashIcon() {
	return { type: 'wallet' as const, walletType: 'cash' as const, bankIcon: undefined };
}

describe('transferWalletOptions', () => {
	it('excludes the selected wallet from the opposite select', () => {
		const wallets = [wallet('a', 'Yandex'), wallet('b', 'Cash'), wallet('c', 'Bank')];
		expect(transferWalletOptions(wallets, 'a')).toEqual([
			{ value: 'b', label: 'Cash', icon: cashIcon() },
			{ value: 'c', label: 'Bank', icon: cashIcon() }
		]);
		expect(transferWalletOptions(wallets, 'b')).toEqual([
			{ value: 'a', label: 'Yandex', icon: cashIcon() },
			{ value: 'c', label: 'Bank', icon: cashIcon() }
		]);
	});

	it('returns all wallets when exclude id is empty', () => {
		const wallets = [wallet('a', 'A'), wallet('b', 'B')];
		expect(transferWalletOptions(wallets, '')).toEqual([
			{ value: 'a', label: 'A', icon: cashIcon() },
			{ value: 'b', label: 'B', icon: cashIcon() }
		]);
	});
});

describe('defaultTransferWalletId', () => {
	it('prefers primary wallet when not excluded', () => {
		const wallets = [wallet('a', 'A'), wallet('b', 'B', true), wallet('c', 'C')];
		expect(defaultTransferWalletId(wallets, 'a')).toBe('b');
	});

	it('falls back to first option when primary is excluded', () => {
		const wallets = [wallet('a', 'A', true), wallet('b', 'B')];
		expect(defaultTransferWalletId(wallets, 'a')).toBe('b');
	});

	it('returns empty string when no other wallet exists', () => {
		expect(defaultTransferWalletId([wallet('a', 'A')], 'a')).toBe('');
	});
});

describe('pickOtherWalletId', () => {
	it('returns another wallet id', () => {
		const wallets = [wallet('a', 'A'), wallet('b', 'B')];
		expect(pickOtherWalletId(wallets, 'a')).toBe('b');
		expect(pickOtherWalletId(wallets, 'b')).toBe('a');
	});

	it('returns empty string when no other wallet exists', () => {
		expect(pickOtherWalletId([wallet('a', 'A')], 'a')).toBe('');
	});
});
