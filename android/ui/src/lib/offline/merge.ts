import {
	getUIMeta,
	type WalletBalanceSummary,
	type Category,
	type Transaction,
	type UIMeta
} from '$lib/api/client';
import { readRefCache } from '$lib/offline/ref-cache';
import { walletsFromUIMeta } from '$lib/select-options';
import { mergeTransactionLists, type WalletNameRef } from '$lib/offline/pending-display';

const UI_META_PATH = '/api/v2/ui/meta';

let mergeWallets: WalletNameRef[] = [];
let mergeCategories: Category[] = [];

function applyMergeMeta(meta: UIMeta): void {
	mergeWallets = walletsFromUIMeta(meta.wallets, meta.banks);
	mergeCategories = [...meta.expense_categories, ...meta.income_categories];
}

/** Load wallet/category names for outbox merge — cache-only unless meta missing. */
export async function refreshMergeMeta(): Promise<void> {
	const cached = readRefCache<UIMeta>(UI_META_PATH);
	if (cached) {
		applyMergeMeta(cached);
		return;
	}
	const meta = await getUIMeta();
	applyMergeMeta(meta);
}

export function mergeOutboxTransactions(transactions: Transaction[]): Transaction[] {
	return mergeTransactionLists(transactions, mergeWallets, mergeCategories);
}

export function mergeMetaWallets(): WalletNameRef[] {
	return mergeWallets;
}

export function mergeMetaCategories(): Category[] {
	return mergeCategories;
}

export function mergeWalletsFallback(wallets: WalletBalanceSummary[]): void {
	if (mergeWallets.length === 0) {
		mergeWallets = wallets.map((a) => ({ id: a.id, name: a.name }));
	}
}
