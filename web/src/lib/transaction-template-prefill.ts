import type {
	TagRef,
	Transaction,
	TransactionTemplate,
	TransactionTemplateUpsert
} from '$lib/api/client';
import { fromCents } from '$lib/money';
import { transferWalletIds } from '$lib/transaction-display';

export type TemplatePrefillWarnings = {
	walletMissing?: boolean;
	toWalletMissing?: boolean;
	categoryMissing?: boolean;
	merchantMissing?: boolean;
};

export type TemplatePrefill = {
	tx: Transaction;
	warnings: TemplatePrefillWarnings;
};

type PrefillContext = {
	activeWalletIds: Set<string>;
	categoryIds: Set<string>;
	shopIds: Set<string>;
	tagIds: Set<string>;
};

/** Map template → Transaction-shaped object for TransactionForm / TransferForm `repeatFrom`. */
export function templateToRepeatFrom(
	tpl: TransactionTemplate,
	ctx: PrefillContext
): TemplatePrefill {
	const warnings: TemplatePrefillWarnings = {};
	let walletId = tpl.wallet_id ?? '';
	if (walletId && !ctx.activeWalletIds.has(walletId)) {
		walletId = '';
		warnings.walletMissing = true;
	}
	let toWalletId = tpl.to_wallet_id ?? '';
	if (toWalletId && !ctx.activeWalletIds.has(toWalletId)) {
		toWalletId = '';
		warnings.toWalletMissing = true;
	}
	let categoryId = tpl.category_id ?? null;
	if (categoryId && !ctx.categoryIds.has(categoryId)) {
		categoryId = null;
		warnings.categoryMissing = true;
	}
	let shopId = tpl.shop_id ?? null;
	if (shopId && !ctx.shopIds.has(shopId)) {
		shopId = null;
		warnings.merchantMissing = true;
	}
	const tags = (tpl.tags ?? []).filter((t) => ctx.tagIds.has(t.id));

	const amount = tpl.amount ?? 0;
	const amountDisplay = tpl.amount != null ? fromCents(tpl.amount) : '';

	const tx: Transaction = {
		id: `template:${tpl.id}`,
		wallet_id: walletId,
		type: tpl.type,
		kind: 'manual',
		amount,
		amount_display: amountDisplay,
		description: tpl.description ?? null,
		shop_id: shopId,
		tags,
		category_id: categoryId,
		subcategory_id: tpl.subcategory_id ?? null,
		transfer_group_id: tpl.type === 'transfer' ? `template:${tpl.id}` : null,
		transfer_wallet_id: tpl.type === 'transfer' ? toWalletId : null,
		transfer_is_out: tpl.type === 'transfer' ? true : undefined,
		transaction_date: '',
		created_at: '',
		updated_at: ''
	};
	return { tx, warnings };
}

/** Build create payload from a journal transaction («Сохранить как шаблон»). */
export function templateUpsertFromTransaction(
	tx: Transaction,
	name: string
): TransactionTemplateUpsert {
	const tagIds = (tx.tags ?? []).map((t: TagRef) => t.id);
	if (tx.type === 'transfer') {
		const { fromWalletId, toWalletId } = transferWalletIds(tx);
		return {
			name,
			type: 'transfer',
			wallet_id: fromWalletId || null,
			to_wallet_id: toWalletId || null,
			amount: tx.amount,
			description: tx.description
		};
	}
	return {
		name,
		type: tx.type === 'income' ? 'income' : 'expense',
		wallet_id: tx.wallet_id || null,
		category_id: tx.category_id,
		subcategory_id: tx.subcategory_id,
		amount: tx.amount,
		description: tx.description,
		shop_id: tx.shop_id ?? null,
		tag_ids: tagIds
	};
}

export function defaultTemplateName(tx: Transaction): string {
	const desc = tx.description?.trim();
	if (desc) return desc.slice(0, 80);
	if (tx.type === 'transfer') {
		return (
			[tx.wallet_name, tx.transfer_wallet_name].filter(Boolean).join(' → ').slice(0, 80) ||
			'Перевод'
		);
	}
	const parts = [tx.category_name, tx.subcategory_name].filter(Boolean);
	if (parts.length) return parts.join(' · ').slice(0, 80);
	return tx.type === 'income' ? 'Доход' : 'Расход';
}

export function hasTemplatePrefillWarnings(w: TemplatePrefillWarnings): boolean {
	return Boolean(w.walletMissing || w.toWalletMissing || w.categoryMissing || w.merchantMissing);
}
