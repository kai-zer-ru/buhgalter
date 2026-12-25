import {
	getTransactionTemplate,
	listWallets,
	listCategories,
	listMerchants,
	listTags,
	type Transaction
} from '$lib/api/client';
import {
	hasTemplatePrefillWarnings,
	templateToRepeatFrom,
	type TemplatePrefillWarnings
} from '$lib/transaction-template-prefill';
import { readRefCache } from '$lib/offline/ref-cache';
import type { TransactionTemplate } from '$lib/api/client';

export async function loadTemplateRepeatFrom(
	templateId: string
): Promise<{ tx: Transaction; warnings: TemplatePrefillWarnings } | null> {
	let tpl =
		readRefCache<TransactionTemplate[]>('/api/v2/transaction-templates')?.find(
			(t) => t.id === templateId
		) ?? null;
	if (!tpl) {
		try {
			tpl = await getTransactionTemplate(templateId);
		} catch {
			return null;
		}
	}
	const [wallets, expenseCats, incomeCats, shops, tags] = await Promise.all([
		listWallets('active').catch(() => []),
		listCategories('expense').catch(() => []),
		listCategories('income').catch(() => []),
		listMerchants().catch(() => []),
		listTags().catch(() => [])
	]);
	return templateToRepeatFrom(tpl, {
		activeWalletIds: new Set(wallets.map((a) => a.id)),
		categoryIds: new Set([...expenseCats, ...incomeCats].map((c) => c.id)),
		shopIds: new Set(shops.map((m) => m.id)),
		tagIds: new Set(tags.map((t) => t.id))
	});
}

export { hasTemplatePrefillWarnings };
