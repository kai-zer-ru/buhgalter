import { beforeEach, describe, expect, it } from 'vitest';
import type { Transaction } from '$lib/api/client';
import {
	canDeleteTransaction,
	canEditTransaction,
	canAttachReceipt,
	canLinkToSubscription,
	canRepeatTransaction,
	dedupeTransferLegs,
	isTransferCommission,
	resolveTransactionSubcategoryName,
	transactionCategoryLabel,
	transactionContributor,
	transferCommissionDisplay
} from './transaction-display';
import { resetRefCacheForTests, subcategoriesRefPath, writeRefCache } from '$lib/offline/ref-cache';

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

describe('canAttachReceipt', () => {
	it('allows expense without receipt', () => {
		expect(canAttachReceipt(tx({ type: 'expense' }))).toBe(true);
	});

	it('blocks when receipt or system category', () => {
		expect(canAttachReceipt(tx({ type: 'expense', receipt_import_id: 'r1' }))).toBe(false);
		expect(canAttachReceipt(tx({ type: 'expense', category_is_system: true }))).toBe(false);
		expect(canAttachReceipt(tx({ type: 'income' }))).toBe(false);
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

describe('transactionCategoryLabel', () => {
	const t = (key: string) => (key === 'transactions.transfer' ? 'Transfer' : key);

	it('uses i18n for transfers regardless of server category name', () => {
		expect(transactionCategoryLabel({ type: 'transfer', category_name: 'transfer' }, t)).toBe(
			'Transfer'
		);
		expect(transactionCategoryLabel({ type: 'transfer', category_name: 'Перевод' }, t)).toBe(
			'Transfer'
		);
	});

	it('uses category name for income and expense', () => {
		expect(transactionCategoryLabel({ type: 'expense', category_name: 'Food' }, t)).toBe('Food');
		expect(transactionCategoryLabel({ type: 'income', category_name: null }, t)).toBe('income');
	});
});

describe('resolveTransactionSubcategoryName', () => {
	beforeEach(() => {
		resetRefCacheForTests();
	});

	it('returns cached name when API name looks like uuid', () => {
		writeRefCache(subcategoriesRefPath('c1'), [
			{
				id: 's1',
				category_id: 'c1',
				name: 'Карусели',
				icon: 'fun',
				sort_order: 0,
				created_at: '2026-09-01T00:00:00Z'
			}
		]);
		expect(
			resolveTransactionSubcategoryName({
				category_id: 'c1',
				subcategory_id: 's1',
				subcategory_name: '95269796-0747-49d2-a4c0-b85a06a48cc0'
			})
		).toBe('Карусели');
	});
});
