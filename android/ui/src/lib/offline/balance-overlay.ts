import type { Transaction } from '$lib/api/client';
import { get } from 'svelte/store';
import { isCurrentMonthApiDatetime, isFutureApiDatetime } from '$lib/dates';
import { toCents } from '$lib/money';
import { getOutboxEntries, outboxTick } from '$lib/offline/store';
import type { OutboxEntry, TransactionPayload, TransferPayload } from '$lib/offline/types';
import {
	findTransferCommissionKopecks,
	listIndexedTransferLegs,
	lookupServerTransaction
} from '$lib/offline/transaction-index';

export type WalletDeltas = {
	balance: Record<string, number>;
	forecast: Record<string, number>;
};

function emptyDeltas(): WalletDeltas {
	return { balance: {}, forecast: {} };
}

function addDelta(
	target: WalletDeltas,
	walletId: string,
	balanceDelta: number,
	forecastDelta: number
): void {
	if (balanceDelta) {
		target.balance[walletId] = (target.balance[walletId] ?? 0) + balanceDelta;
	}
	if (forecastDelta) {
		target.forecast[walletId] = (target.forecast[walletId] ?? 0) + forecastDelta;
	}
}

function mergeDeltas(into: WalletDeltas, from: WalletDeltas): void {
	for (const [id, delta] of Object.entries(from.balance)) {
		addDelta(into, id, delta, 0);
	}
	for (const [id, delta] of Object.entries(from.forecast)) {
		addDelta(into, id, 0, delta);
	}
}

function subtractDeltas(into: WalletDeltas, from: WalletDeltas): void {
	for (const [id, delta] of Object.entries(from.balance)) {
		addDelta(into, id, -delta, 0);
	}
	for (const [id, delta] of Object.entries(from.forecast)) {
		addDelta(into, id, 0, -delta);
	}
}

function signedAmount(type: 'income' | 'expense', amountKopecks: number): number {
	return type === 'income' ? amountKopecks : -amountKopecks;
}

function effectForManualOrFuture(
	walletId: string,
	signedKopecks: number,
	isManual: boolean,
	isFutureInMonth: boolean
): WalletDeltas {
	const out = emptyDeltas();
	if (isManual) {
		addDelta(out, walletId, signedKopecks, signedKopecks);
	} else if (isFutureInMonth) {
		addDelta(out, walletId, 0, signedKopecks);
	}
	return out;
}

export function effectFromTransactionPayload(
	payload: TransactionPayload,
	tz: string
): WalletDeltas {
	const amount = toCents(payload.amount);
	const signed = signedAmount(payload.type, amount);
	const future = isFutureApiDatetime(payload.transaction_date, tz);
	const inMonth = isCurrentMonthApiDatetime(payload.transaction_date, tz);
	return effectForManualOrFuture(payload.wallet_id, signed, !future, future && inMonth);
}

export function effectFromTransferPayload(payload: TransferPayload, tz: string): WalletDeltas {
	const amount = toCents(payload.amount);
	const commission = toCents(payload.commission ?? '0');
	const toAmount = toCents(payload.to_amount?.trim() ? payload.to_amount : payload.amount);
	const fromTotal = amount + commission;
	const future = isFutureApiDatetime(payload.transaction_date, tz);
	const inMonth = isCurrentMonthApiDatetime(payload.transaction_date, tz);
	const out = emptyDeltas();
	if (!future) {
		addDelta(out, payload.from_wallet_id, -fromTotal, -fromTotal);
		addDelta(out, payload.to_wallet_id, toAmount, toAmount);
	} else if (inMonth) {
		addDelta(out, payload.from_wallet_id, 0, -fromTotal);
		addDelta(out, payload.to_wallet_id, 0, toAmount);
	}
	return out;
}

export function effectFromServerTransaction(tx: Transaction, tz: string): WalletDeltas {
	if (tx.type === 'transfer') {
		if (!tx.transfer_is_out || !tx.transfer_wallet_id) return emptyDeltas();
		const commission = tx.transfer_group_id
			? findTransferCommissionKopecks(tx.transfer_group_id)
			: 0;
		const inLeg = tx.transfer_group_id
			? listIndexedTransferLegs(tx.transfer_group_id).find(
					(leg) => leg.wallet_id === tx.transfer_wallet_id && leg.type === 'transfer'
				)
			: undefined;
		const toAmount = inLeg?.amount ?? tx.amount;
		const isManual = tx.kind !== 'future';
		const inMonth = isCurrentMonthApiDatetime(tx.transaction_date, tz);
		const out = emptyDeltas();
		if (isManual) {
			addDelta(out, tx.wallet_id, -(tx.amount + commission), -(tx.amount + commission));
			addDelta(out, tx.transfer_wallet_id, toAmount, toAmount);
		} else if (inMonth) {
			addDelta(out, tx.wallet_id, 0, -(tx.amount + commission));
			addDelta(out, tx.transfer_wallet_id, 0, toAmount);
		}
		return out;
	}
	const signed = signedAmount(tx.type as 'income' | 'expense', tx.amount);
	const isManual = tx.kind !== 'future';
	const inMonth = isCurrentMonthApiDatetime(tx.transaction_date, tz);
	return effectForManualOrFuture(tx.wallet_id, signed, isManual, !isManual && inMonth);
}

function effectFromOutboxEntry(entry: OutboxEntry, tz: string): WalletDeltas | null {
	if (!entry.payload || entry.op === 'delete') return null;
	if (entry.kind === 'transaction') {
		return effectFromTransactionPayload(entry.payload as TransactionPayload, tz);
	}
	return effectFromTransferPayload(entry.payload as TransferPayload, tz);
}

function baselineEffect(entry: OutboxEntry, tz: string): WalletDeltas | null {
	if (entry.isLocalOnly && entry.op === 'update') {
		return null;
	}
	if (entry.op === 'delete' || entry.op === 'update') {
		const tx = lookupServerTransaction(entry.entityKey);
		if (tx) return effectFromServerTransaction(tx, tz);
	}
	return null;
}

/** Net balance/forecast deltas from pending outbox (relative to last server snapshot). */
let cachedDeltas: WalletDeltas | null = null;
let cachedOutboxTick = -1;
let cachedTz = '';

export function computeOutboxWalletDeltas(tz: string): WalletDeltas {
	const tick = get(outboxTick);
	if (cachedDeltas && cachedOutboxTick === tick && cachedTz === tz) {
		return cachedDeltas;
	}
	const net = emptyDeltas();
	for (const entry of getOutboxEntries()) {
		if (entry.op === 'delete') {
			const old = baselineEffect(entry, tz);
			if (old) subtractDeltas(net, old);
			continue;
		}
		if (entry.op === 'update') {
			const old = baselineEffect(entry, tz);
			if (old) subtractDeltas(net, old);
			const next = effectFromOutboxEntry(entry, tz);
			if (next) mergeDeltas(net, next);
			continue;
		}
		if (entry.op === 'create') {
			const created = effectFromOutboxEntry(entry, tz);
			if (created) mergeDeltas(net, created);
		}
	}
	cachedDeltas = net;
	cachedOutboxTick = tick;
	cachedTz = tz;
	return net;
}

export function resetOutboxDeltasCacheForTests(): void {
	cachedDeltas = null;
	cachedOutboxTick = -1;
	cachedTz = '';
}

export function applyWalletDeltas(
	balanceKopecks: number,
	forecastKopecks: number,
	walletId: string,
	deltas: WalletDeltas
): { balance: number; forecast: number } {
	return {
		balance: balanceKopecks + (deltas.balance[walletId] ?? 0),
		forecast: forecastKopecks + (deltas.forecast[walletId] ?? 0)
	};
}
