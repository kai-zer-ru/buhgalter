import { describe, expect, it } from 'vitest';
import type { Wallet } from '$lib/api/client';
import {
	walletGroupKind,
	walletGroupLabelKey,
	walletOwnershipLabelKey,
	groupWalletsByOwnership,
	groupWalletsByType,
	groupWalletsForDisplay
} from './group-by-type';

function wallet(id: string, type: Wallet['type'], isPrimary = false): Wallet {
	return {
		id,
		name: id,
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

describe('groupWalletsByType', () => {
	it('groups cash, bank, and credit cards in order', () => {
		const groups = groupWalletsByType([
			wallet('bank-2', 'bank'),
			wallet('card-1', 'credit_card'),
			wallet('cash-1', 'cash'),
			wallet('bank-1', 'bank')
		]);

		expect(groups.map((g) => g.map((a) => a.id))).toEqual([
			['cash-1', 'bank-2', 'bank-1'],
			['card-1']
		]);
	});

	it('puts deposits in a separate group after credit cards', () => {
		const groups = groupWalletsByType([
			wallet('dep-1', 'deposit'),
			wallet('cash-1', 'cash'),
			wallet('card-1', 'credit_card')
		]);
		expect(groups.map((g) => g.map((a) => a.id))).toEqual([['cash-1'], ['card-1'], ['dep-1']]);
	});

	it('puts primary bank after all cash wallets', () => {
		const groups = groupWalletsByType([
			wallet('bank-other', 'bank'),
			wallet('cash-1', 'cash'),
			wallet('bank-primary', 'bank', true),
			wallet('bank-2', 'bank')
		]);

		expect(groups[0]?.map((a) => a.id)).toEqual(['cash-1', 'bank-primary', 'bank-other', 'bank-2']);
	});

	it('puts primary cash first', () => {
		const groups = groupWalletsByType([
			wallet('cash-2', 'cash'),
			wallet('bank-1', 'bank'),
			wallet('cash-primary', 'cash', true)
		]);

		expect(groups[0]?.map((a) => a.id)).toEqual(['cash-primary', 'cash-2', 'bank-1']);
	});

	it('omits empty groups', () => {
		const groups = groupWalletsByType([wallet('cash-1', 'cash'), wallet('bank-1', 'bank')]);

		expect(groups.map((g) => g.map((a) => a.type))).toEqual([['cash', 'bank']]);
	});
});

describe('walletGroupKind', () => {
	it('detects my funds and credit funds groups', () => {
		const groups = groupWalletsByType([wallet('cash-1', 'cash'), wallet('card-1', 'credit_card')]);

		expect(walletGroupKind(groups[0])).toBe('my_funds');
		expect(walletGroupKind(groups[1])).toBe('credit_funds');
	});

	it('maps kinds to i18n keys', () => {
		expect(walletGroupLabelKey('my_funds')).toBe('wallets.group.myFunds');
		expect(walletGroupLabelKey('credit_funds')).toBe('wallets.group.creditFunds');
		expect(walletGroupLabelKey('deposit')).toBe('wallets.group.deposit');
	});

	it('detects the deposit group', () => {
		const groups = groupWalletsByType([wallet('dep-1', 'deposit')]);
		expect(walletGroupKind(groups[0])).toBe('deposit');
	});
});

describe('groupWalletsForDisplay', () => {
	it('puts family groups after personal, keeping type order', () => {
		const groups = groupWalletsForDisplay(
			[
				wallet('hh-bank', 'bank'),
				wallet('cash-1', 'cash'),
				wallet('hh-card', 'credit_card'),
				wallet('card-1', 'credit_card')
			].map((acc) => ({
				...acc,
				scope: acc.id.startsWith('hh-') ? 'family' : 'personal'
			}))
		);

		expect(groups.map((g) => g.wallets.map((a) => a.id))).toEqual([
			['cash-1'],
			['card-1'],
			['hh-bank'],
			['hh-card']
		]);
		expect(groups.map((g) => g.ownership)).toEqual(['personal', 'personal', 'family', 'family']);

		const sections = groupWalletsByOwnership(groups);
		expect(sections.map((s) => [s.ownership, s.groups.length])).toEqual([
			['personal', 2],
			['family', 2]
		]);
		expect(sections[1]?.groups.map((g) => g.kind)).toEqual(['my_funds', 'credit_funds']);
	});

	it('keeps one family heading even if fund groups are not consecutive', () => {
		const sections = groupWalletsByOwnership([
			{ ownership: 'family', kind: 'my_funds', wallets: [wallet('hh-cash', 'cash')] },
			{ ownership: 'personal', kind: 'my_funds', wallets: [wallet('cash-1', 'cash')] },
			{
				ownership: 'family',
				kind: 'credit_funds',
				wallets: [wallet('hh-card', 'credit_card')]
			}
		]);
		expect(sections.map((s) => [s.ownership, s.groups.map((g) => g.kind)])).toEqual([
			['personal', ['my_funds']],
			['family', ['my_funds', 'credit_funds']]
		]);
	});
});

describe('walletOwnershipLabelKey', () => {
	it('uses team label for family sections when the group is a team', () => {
		expect(walletOwnershipLabelKey('personal')).toBe('family.wallets.personal');
		expect(walletOwnershipLabelKey('family')).toBe('family.kind.family');
		expect(walletOwnershipLabelKey('family', 'team')).toBe('family.kind.team');
	});
});
