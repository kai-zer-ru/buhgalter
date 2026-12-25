import { describe, expect, it } from 'vitest';
import type { Transaction } from '$lib/api/client';
import {
	canDeleteTransaction,
	canEditTransaction,
	canLinkToSubscription,
	canRepeatTransaction,
	dedupeTransferLegs,
	isTransferCommission,
	transactionContributor,
	transferCommissionDisplay
} from './transaction-display';

function tx(overrides: Partial<Transaction> = {}): Transaction {
	return {
		id: 'tx-1',
		wallet_id: 'acc-1',
		type: 'expense',
		amount: 1000,
		amount_display: '10.00',
		kind: 'manual',
		description: null,
		category_id: null,
		subcategory_id: null,
		transaction_date: '2026-01-01T12:00:00Z',
		created_at: '2026-01-01T12:00:00Z',
		updated_at: '2026-01-01T12:00:00Z',
		...overrides
	};
}

describe('canRepeatTransaction', () => {
	it('allows regular income and expense', () => {
		expect(canRepeatTransaction(tx({ type: 'expense' }))).toBe(true);
		expect(canRepeatTransaction(tx({ type: 'income' }))).toBe(true);
	});

	it('allows transfers', () => {
		expect(
			canRepeatTransaction(
				tx({ type: 'transfer', transfer_group_id: 'grp-1', transfer_is_out: true })
			)
		).toBe(true);
	});

	it('blocks credit-linked payments like edit', () => {
		expect(canRepeatTransaction(tx({ credit_payment_linked: true }))).toBe(false);
		expect(canEditTransaction(tx({ credit_payment_linked: true }))).toBe(false);
		expect(canEditTransaction(tx({ interest_accrual: true }))).toBe(false);
	});

	it('blocks income and expense with system category', () => {
		expect(canRepeatTransaction(tx({ type: 'expense', category_is_system: true }))).toBe(false);
		expect(canRepeatTransaction(tx({ type: 'income', category_is_system: true }))).toBe(false);
	});
});

describe('canDeleteTransaction', () => {
	it('allows delete when deletable is omitted or true', () => {
		expect(canDeleteTransaction(tx())).toBe(true);
		expect(canDeleteTransaction(tx({ deletable: true }))).toBe(true);
	});

	it('blocks delete when deletable is false', () => {
		expect(canDeleteTransaction(tx({ deletable: false }))).toBe(false);
	});

	it('blocks transfer-linked commission', () => {
		const commission = tx({
			type: 'expense',
			transfer_group_id: 'grp-1',
			category_is_system: true
		});
		expect(isTransferCommission(commission)).toBe(true);
		expect(canEditTransaction(commission)).toBe(false);
		expect(canDeleteTransaction(commission)).toBe(false);
	});
});

describe('canLinkToSubscription', () => {
	it('allows expense without subscription_id', () => {
		expect(canLinkToSubscription(tx({ type: 'expense' }))).toBe(true);
	});

	it('blocks income, transfer, subscription, and credit payment', () => {
		expect(canLinkToSubscription(tx({ type: 'income' }))).toBe(false);
		expect(canLinkToSubscription(tx({ type: 'transfer', transfer_group_id: 'grp-1' }))).toBe(false);
		expect(canLinkToSubscription(tx({ type: 'expense', subscription_id: 'sub-1' }))).toBe(false);
		expect(canLinkToSubscription(tx({ type: 'expense', credit_payment_linked: true }))).toBe(false);
	});
});

describe('dedupeTransferLegs', () => {
	it('hides transfer-linked commission expense', () => {
		const out = tx({
			id: 'out',
			type: 'transfer',
			transfer_group_id: 'g1',
			transfer_is_out: true,
			created_at: '2026-01-01T12:00:00.000Z',
			commission: 500,
			commission_display: '5.00'
		});
		const inn = tx({
			id: 'in',
			type: 'transfer',
			transfer_group_id: 'g1',
			transfer_is_out: false,
			created_at: '2026-01-01T12:00:00.001Z'
		});
		const commission = tx({
			id: 'fee',
			type: 'expense',
			transfer_group_id: 'g1',
			amount: 500,
			amount_display: '5.00',
			created_at: '2026-01-01T12:00:00.002Z'
		});
		expect(dedupeTransferLegs([out, inn, commission]).map((t) => t.id)).toEqual(['out']);
		expect(transferCommissionDisplay(out)).toBe('5.00');
	});
});

describe('masked transfers', () => {
	it('hides edit and delete when the other wallet is masked', () => {
		const masked = tx({
			type: 'transfer',
			transfer_group_id: 'g1',
			transfer_is_out: true,
			transfer_wallet_masked: true,
			transfer_wallet_label: 'Личный счёт Иван'
		});
		expect(canEditTransaction(masked)).toBe(false);
		expect(canDeleteTransaction(masked)).toBe(false);
	});
});

describe('transactionContributor', () => {
	it('hides the line for own family transactions', () => {
		expect(
			transactionContributor(
				{
					scope: 'family',
					created_by: { user_id: 'me', display_name: 'Max' }
				},
				'me'
			)
		).toBeNull();
	});

	it('shows another member and a deleted author', () => {
		expect(
			transactionContributor(
				{
					scope: 'family',
					created_by: { user_id: 'b', display_name: 'Ivan' }
				},
				'me'
			)
		).toEqual({ kind: 'other', name: 'Ivan' });
		expect(transactionContributor({ scope: 'family', created_by: null }, 'me')).toEqual({
			kind: 'deleted'
		});
	});
});
