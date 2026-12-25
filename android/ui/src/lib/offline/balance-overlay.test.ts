import { describe, expect, it, beforeEach } from 'vitest';
import type { Transaction } from '$lib/api/client';
import {
	computeOutboxWalletDeltas,
	effectFromTransactionPayload,
	effectFromTransferPayload,
	resetOutboxDeltasCacheForTests
} from '$lib/offline/balance-overlay';
import {
	enqueueTransactionCreate,
	enqueueTransactionDelete,
	enqueueTransactionUpdate,
	enqueueTransferCreate,
	resetOutboxForTests
} from '$lib/offline/store';
import {
	indexTransactions,
	flushTransactionIndexForTests,
	resetTransactionIndexForTests
} from '$lib/offline/transaction-index';
import { makeLocalKey } from '$lib/offline/types';

const tz = 'Europe/Moscow';
const pastDate = '2026-07-01 10:00:00';

beforeEach(() => {
	resetOutboxForTests();
	resetTransactionIndexForTests();
	resetOutboxDeltasCacheForTests();
});

describe('effectFromTransactionPayload', () => {
	it('expense in the past reduces balance', () => {
		const effect = effectFromTransactionPayload(
			{
				wallet_id: 'acc-1',
				type: 'expense',
				amount: '100.00',
				transaction_date: pastDate
			},
			tz
		);
		expect(effect.balance['acc-1']).toBe(-10_000);
		expect(effect.forecast['acc-1']).toBe(-10_000);
	});
});

describe('computeOutboxWalletDeltas', () => {
	it('create offline expense adjusts balance', () => {
		enqueueTransactionCreate(makeLocalKey(), {
			wallet_id: 'acc-1',
			type: 'expense',
			amount: '50.00',
			transaction_date: pastDate
		});
		const deltas = computeOutboxWalletDeltas(tz);
		expect(deltas.balance['acc-1']).toBe(-5_000);
	});

	it('update server transaction replaces effect', () => {
		const serverTx: Transaction = {
			id: 'tx-1',
			wallet_id: 'acc-1',
			type: 'expense',
			kind: 'manual',
			amount: 10_000,
			amount_display: '100.00',
			description: null,
			category_id: null,
			subcategory_id: null,
			transaction_date: pastDate,
			created_at: pastDate,
			updated_at: pastDate
		};
		indexTransactions([serverTx]);
		flushTransactionIndexForTests();
		enqueueTransactionUpdate('tx-1', {
			wallet_id: 'acc-1',
			type: 'expense',
			amount: '30.00',
			transaction_date: pastDate
		});
		const deltas = computeOutboxWalletDeltas(tz);
		expect(deltas.balance['acc-1']).toBe(7_000);
	});

	it('delete server transaction reverts effect', () => {
		indexTransactions([
			{
				id: 'tx-2',
				wallet_id: 'acc-2',
				type: 'income',
				kind: 'manual',
				amount: 20_000,
				amount_display: '200.00',
				description: null,
				category_id: null,
				subcategory_id: null,
				transaction_date: pastDate,
				created_at: pastDate,
				updated_at: pastDate
			}
		]);
		flushTransactionIndexForTests();
		enqueueTransactionDelete('tx-2');
		const deltas = computeOutboxWalletDeltas(tz);
		expect(deltas.balance['acc-2']).toBe(-20_000);
	});
});

describe('effectFromTransferPayload FX', () => {
	it('credits the destination with to_amount, not the source amount', () => {
		const effect = effectFromTransferPayload(
			{
				from_wallet_id: 'rub',
				to_wallet_id: 'gbp',
				amount: '9000.00',
				to_amount: '100.00',
				transaction_date: pastDate
			},
			tz
		);
		expect(effect.balance['rub']).toBe(-900_000);
		expect(effect.balance['gbp']).toBe(10_000);
	});

	it('queues FX overlay via outbox', () => {
		enqueueTransferCreate(makeLocalKey(), {
			from_wallet_id: 'rub',
			to_wallet_id: 'gbp',
			amount: '9000.00',
			to_amount: '100.00',
			transaction_date: pastDate
		});
		const deltas = computeOutboxWalletDeltas(tz);
		expect(deltas.balance['rub']).toBe(-900_000);
		expect(deltas.balance['gbp']).toBe(10_000);
	});
});
