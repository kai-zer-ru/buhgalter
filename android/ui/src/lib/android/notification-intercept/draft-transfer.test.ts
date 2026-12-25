import { describe, expect, it } from 'vitest';
import {
	canPairDraftsAsTransfer,
	findUniqueTransferComplement,
	listUniqueTransferPairs,
	unpairedInterceptDrafts,
	countVisibleInterceptItems,
	transferPrefillFromDrafts,
	TRANSFER_PAIR_WINDOW_MS
} from './draft-transfer';
import type { InterceptDraft, ParsedPurchase } from './types';

function draft(
	id: string,
	kind: 'purchase' | 'income',
	extra: Partial<ParsedPurchase> & { walletId?: string; createdAt?: string } = {}
): InterceptDraft {
	const { walletId, createdAt, ...parsed } = extra;
	return {
		id,
		createdAt: createdAt ?? '2026-09-22T10:00:00.000Z',
		walletId,
		parsed: {
			bankId: parsed.bankId ?? 'tinkoff',
			packageName: parsed.packageName ?? 'com.idamob.tinkoff.android',
			amount: parsed.amount ?? '1500.00',
			occurredAt: parsed.occurredAt ?? '2026-09-22T10:00:00.000Z',
			merchantText: parsed.merchantText ?? (kind === 'income' ? 'Пополнение' : 'Перевод'),
			rawHash: parsed.rawHash ?? id,
			kind,
			last4: parsed.last4
		}
	};
}

describe('draft transfer pairing', () => {
	const expense = draft('e1', 'purchase', { bankId: 'tinkoff', walletId: 'acc-t' });
	const income = draft('i1', 'income', {
		bankId: 'sberbank',
		packageName: 'ru.sberbankmobile',
		walletId: 'acc-s'
	});

	it('pairs expense and income with same amount and different wallets', () => {
		expect(canPairDraftsAsTransfer(expense, income)).toBe(true);
	});

	it('rejects same type', () => {
		const otherExpense = draft('e2', 'purchase', { bankId: 'sberbank', walletId: 'acc-s' });
		expect(canPairDraftsAsTransfer(expense, otherExpense)).toBe(false);
	});

	it('rejects different amounts', () => {
		const other = draft('i2', 'income', {
			bankId: 'sberbank',
			walletId: 'acc-s',
			amount: '1500.01'
		});
		expect(canPairDraftsAsTransfer(expense, other)).toBe(false);
	});

	it('rejects the same wallet', () => {
		const sameAcc = draft('i2', 'income', { bankId: 'sberbank', walletId: 'acc-t' });
		expect(canPairDraftsAsTransfer(expense, sameAcc)).toBe(false);
	});

	it('rejects same bank when wallets are unknown', () => {
		const a = draft('e2', 'purchase', { bankId: 'tinkoff' });
		const b = draft('i2', 'income', { bankId: 'tinkoff' });
		expect(canPairDraftsAsTransfer(a, b)).toBe(false);
	});

	it('allows same bank when wallets differ', () => {
		const a = draft('e2', 'purchase', { bankId: 'tinkoff', walletId: 'card' });
		const b = draft('i2', 'income', { bankId: 'tinkoff', walletId: 'save' });
		expect(canPairDraftsAsTransfer(a, b)).toBe(true);
	});

	it('allows different banks when wallets are unknown', () => {
		const a = draft('e2', 'purchase', { bankId: 'tinkoff' });
		const b = draft('i2', 'income', { bankId: 'sberbank' });
		expect(canPairDraftsAsTransfer(a, b)).toBe(true);
	});

	it('rejects drafts outside the time window', () => {
		const late = draft('i2', 'income', {
			bankId: 'sberbank',
			walletId: 'acc-s',
			occurredAt: new Date(
				Date.parse(expense.parsed.occurredAt) + TRANSFER_PAIR_WINDOW_MS + 1000
			).toISOString()
		});
		expect(canPairDraftsAsTransfer(expense, late)).toBe(false);
	});

	it('finds a unique complement', () => {
		expect(findUniqueTransferComplement(expense, [expense, income])?.id).toBe('i1');
	});

	it('does not pair when several complements match', () => {
		const income2 = draft('i2', 'income', {
			bankId: 'alfabank',
			walletId: 'acc-a'
		});
		expect(findUniqueTransferComplement(expense, [expense, income, income2])).toBeNull();
	});

	it('lists unique pairs only', () => {
		const noise = draft('e3', 'purchase', {
			bankId: 'yandex',
			walletId: 'acc-y',
			amount: '80.00'
		});
		expect(listUniqueTransferPairs([expense, income, noise])).toEqual([
			{ from: expense, to: income }
		]);
	});

	it('hides unique pair members from the unpaired list', () => {
		const noise = draft('e3', 'purchase', {
			bankId: 'yandex',
			walletId: 'acc-y',
			amount: '80.00'
		});
		expect(unpairedInterceptDrafts([expense, income, noise])).toEqual([noise]);
		expect(unpairedInterceptDrafts([expense, income])).toEqual([]);
		expect(countVisibleInterceptItems([expense, income])).toBe(1);
		expect(countVisibleInterceptItems([expense, income, noise])).toBe(2);
	});

	it('builds transfer prefill from a pair', () => {
		const prefill = transferPrefillFromDrafts(income, expense);
		expect(prefill).toEqual({
			fromWalletId: 'acc-t',
			toWalletId: 'acc-s',
			amount: '1500.00',
			occurredAt: '2026-09-22T10:00:00.000Z',
			draftIds: ['e1', 'i1']
		});
	});

	it('builds one-sided prefill from an expense draft', () => {
		expect(transferPrefillFromDrafts(expense)).toMatchObject({
			fromWalletId: 'acc-t',
			toWalletId: undefined,
			amount: '1500.00',
			draftIds: ['e1']
		});
	});

	it('builds one-sided prefill from an income draft', () => {
		expect(transferPrefillFromDrafts(income)).toMatchObject({
			fromWalletId: undefined,
			toWalletId: 'acc-s',
			draftIds: ['i1']
		});
	});

	it('uses the earlier occurredAt for a pair', () => {
		const laterIncome = draft('i3', 'income', {
			bankId: 'sberbank',
			walletId: 'acc-s',
			occurredAt: '2026-09-22T10:05:00.000Z'
		});
		expect(transferPrefillFromDrafts(expense, laterIncome)?.occurredAt).toBe(
			'2026-09-22T10:00:00.000Z'
		);
	});

	it('returns null prefill for drafts that are not a transfer pair', () => {
		const otherExpense = draft('e2', 'purchase', { bankId: 'sberbank', walletId: 'acc-s' });
		expect(transferPrefillFromDrafts(expense, otherExpense)).toBeNull();
	});

	it('solo expense (перевод по) has no pair', () => {
		expect(findUniqueTransferComplement(expense, [expense])).toBeNull();
		expect(listUniqueTransferPairs([expense])).toEqual([]);
		expect(countVisibleInterceptItems([expense])).toBe(1);
	});

	it('solo income (перевод от) has no pair', () => {
		expect(findUniqueTransferComplement(income, [income])).toBeNull();
		expect(listUniqueTransferPairs([income])).toEqual([]);
		expect(countVisibleInterceptItems([income])).toBe(1);
	});

	it('pairs WB-style expense with mirror income same amount in window', () => {
		const wbOut = draft('wb-out', 'purchase', {
			bankId: 'wbbank',
			packageName: 'com.wildberries.ru',
			walletId: 'acc-wb',
			amount: '500.00',
			merchantText: 'Ольга Викторовна К.',
			occurredAt: '2026-10-17T07:18:00.000Z'
		});
		const sberIn = draft('sber-in', 'income', {
			bankId: 'sberbank',
			packageName: 'ru.sberbankmobile',
			walletId: 'acc-s',
			amount: '500.00',
			merchantText: 'Ольга',
			occurredAt: '2026-10-17T07:19:00.000Z'
		});
		expect(canPairDraftsAsTransfer(wbOut, sberIn)).toBe(true);
		expect(listUniqueTransferPairs([wbOut, sberIn])).toEqual([{ from: wbOut, to: sberIn }]);
		expect(countVisibleInterceptItems([wbOut, sberIn])).toBe(1);
	});

	it('does not pair when amounts differ', () => {
		const wbOut = draft('wb-out', 'purchase', {
			bankId: 'wbbank',
			walletId: 'acc-wb',
			amount: '500.00'
		});
		const sberIn = draft('sber-in', 'income', {
			bankId: 'sberbank',
			walletId: 'acc-s',
			amount: '501.00'
		});
		expect(canPairDraftsAsTransfer(wbOut, sberIn)).toBe(false);
		expect(listUniqueTransferPairs([wbOut, sberIn])).toEqual([]);
	});

	it('does not pair outside the 2h window', () => {
		const wbOut = draft('wb-out', 'purchase', {
			bankId: 'wbbank',
			walletId: 'acc-wb',
			amount: '500.00',
			occurredAt: '2026-10-17T07:18:00.000Z'
		});
		const sberIn = draft('sber-in', 'income', {
			bankId: 'sberbank',
			walletId: 'acc-s',
			amount: '500.00',
			occurredAt: new Date(
				Date.parse('2026-10-17T07:18:00.000Z') + TRANSFER_PAIR_WINDOW_MS + 60_000
			).toISOString()
		});
		expect(canPairDraftsAsTransfer(wbOut, sberIn)).toBe(false);
	});
});
