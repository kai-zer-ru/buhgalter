import type {
	Wallet,
	BudgetItem,
	Category,
	Credit,
	Debt,
	Debtor,
	Shop,
	RecurringOperation,
	Subcategory,
	Subscription,
	Tag,
	Transaction,
	UIMetaWalletRef
} from '$lib/api/client';
import {
	categoriesRefPath,
	invalidateRefCache,
	invalidateRefCachePrefix,
	persistStableOfflineCatalog,
	publishRefCachePath,
	readRefCache,
	readRefCacheActive,
	readStableOfflineCatalog,
	subcategoriesRefPath
} from '$lib/offline/ref-cache';
import { makeLocalKey } from '$lib/offline/types';
import {
	debtorDetailPath,
	recomputeDebtsSummaryFromCache,
	resolveDebtorDetailOffline
} from '$lib/offline/section-fallbacks';

const UI_META_PATH = '/api/v2/ui/meta';
const DEBTORS_PATH = '/api/v2/debtors';
const MERCHANTS_PATH = '/api/v2/shops';
const TAGS_PATH = '/api/v2/tags';
const ACCOUNTS_ACTIVE = '/api/v2/wallets?status=active';
const ACCOUNTS_ARCHIVED = '/api/v2/wallets?status=archived';
const ACCOUNTS_ALL = '/api/v2/wallets';
const CREDITS_ACTIVE = '/api/v2/credits?status=active';
const CREDITS_CLOSED = '/api/v2/credits?status=closed';
const RECURRING_PATH = '/api/v2/recurring-operations';
const SUBSCRIPTIONS_PATH = '/api/v2/subscriptions';

export function creditDetailPath(id: string): string {
	return `/api/v2/credits/${id}`;
}

export function patchRefCacheList<T>(path: string, mutator: (list: T[]) => T[]): boolean {
	const cached = readRefCache<T[]>(path);
	if (cached === null) return false;
	publishRefCachePath(path, mutator([...cached]));
	return true;
}

export function prependRefCacheList<T>(path: string, item: T): boolean {
	const cached = readRefCache<T[]>(path);
	if (cached === null) {
		publishRefCachePath(path, [item]);
		return true;
	}
	publishRefCachePath(path, [item, ...cached]);
	return true;
}

export function replaceRefCacheListItem<T extends { id: string }>(path: string, item: T): boolean {
	return patchRefCacheList<T>(path, (list) => list.map((row) => (row.id === item.id ? item : row)));
}

export function removeRefCacheListItem<T extends { id: string }>(
	path: string,
	id: string
): boolean {
	return patchRefCacheList<T>(path, (list) => list.filter((row) => row.id !== id));
}

function readUIMetaCategories(): {
	expense: Category[];
	income: Category[];
} | null {
	const meta = readRefCache<{
		expense_categories: Category[];
		income_categories: Category[];
	}>(UI_META_PATH);
	if (!meta) return null;
	return { expense: meta.expense_categories, income: meta.income_categories };
}

function writeUIMetaCategories(expense: Category[], income: Category[]): void {
	const meta = readRefCache<Record<string, unknown>>(UI_META_PATH);
	if (!meta) return;
	publishRefCachePath(UI_META_PATH, {
		...meta,
		expense_categories: expense,
		income_categories: income
	});
	seedCategoryListCaches(expense, income);
}

function seedCategoryListCaches(expense: Category[], income: Category[]): void {
	publishRefCachePath(categoriesRefPath('expense'), expense);
	publishRefCachePath(categoriesRefPath('income'), income);
	publishRefCachePath(categoriesRefPath(), [...expense, ...income]);
}

export function onCategoryCreated(category: Category): void {
	const typePath = categoriesRefPath(category.type);
	prependRefCacheList(typePath, category);
	prependRefCacheList(categoriesRefPath(), category);
	const meta = readUIMetaCategories();
	if (meta) {
		if (category.type === 'expense') {
			writeUIMetaCategories([category, ...meta.expense], meta.income);
		} else {
			writeUIMetaCategories(meta.expense, [category, ...meta.income]);
		}
	}
}

export function onCategoryUpdated(category: Category): void {
	const typePath = categoriesRefPath(category.type);
	replaceRefCacheListItem(typePath, category);
	replaceRefCacheListItem(categoriesRefPath(), category);
	const meta = readUIMetaCategories();
	if (meta) {
		if (category.type === 'expense') {
			writeUIMetaCategories(
				meta.expense.map((c) => (c.id === category.id ? category : c)),
				meta.income
			);
		} else {
			writeUIMetaCategories(
				meta.expense,
				meta.income.map((c) => (c.id === category.id ? category : c))
			);
		}
	}
}

export function onCategoryDeleted(id: string, type: 'income' | 'expense'): void {
	removeRefCacheListItem(categoriesRefPath(type), id);
	removeRefCacheListItem(categoriesRefPath(), id);
	invalidateRefCache(subcategoriesRefPath(id));
	const meta = readUIMetaCategories();
	if (meta) {
		if (type === 'expense') {
			writeUIMetaCategories(
				meta.expense.filter((c) => c.id !== id),
				meta.income
			);
		} else {
			writeUIMetaCategories(
				meta.expense,
				meta.income.filter((c) => c.id !== id)
			);
		}
	}
}

function bumpCategorySubcategoryCount(categoryId: string, delta: number): void {
	const patch = (list: Category[]) =>
		list.map((c) =>
			c.id === categoryId
				? { ...c, subcategory_count: Math.max(0, c.subcategory_count + delta) }
				: c
		);
	patchRefCacheList<Category>(categoriesRefPath(), patch);
	const meta = readUIMetaCategories();
	if (!meta) return;
	const inExpense = meta.expense.some((c) => c.id === categoryId);
	if (inExpense) {
		writeUIMetaCategories(patch(meta.expense), meta.income);
	} else {
		writeUIMetaCategories(meta.expense, patch(meta.income));
	}
}

export function onSubcategoryCreated(sub: Subcategory): void {
	const path = subcategoriesRefPath(sub.category_id);
	const cached = readRefCache<Subcategory[]>(path);
	if (cached?.some((row) => row.id === sub.id)) {
		replaceRefCacheListItem(path, sub);
		return;
	}
	prependRefCacheList(path, sub);
	bumpCategorySubcategoryCount(sub.category_id, 1);
}

export function onSubcategoryUpdated(sub: Subcategory): void {
	replaceRefCacheListItem(subcategoriesRefPath(sub.category_id), sub);
}

export function onSubcategoriesReordered(categoryId: string, subs: Subcategory[]): void {
	publishRefCachePath(subcategoriesRefPath(categoryId), subs);
}

export function onSubcategoryDeleted(categoryId: string, subId: string): void {
	removeRefCacheListItem<Subcategory>(subcategoriesRefPath(categoryId), subId);
	bumpCategorySubcategoryCount(categoryId, -1);
}

/** Patch subcategory list when a transaction creates or links a subcategory inline. */
export function ensureSubcategoryInCacheFromTransaction(
	tx: Pick<Transaction, 'category_id' | 'subcategory_id' | 'subcategory_name' | 'subcategory_icon'>
): void {
	if (!tx.category_id || !tx.subcategory_id || !tx.subcategory_name) return;
	const sub: Subcategory = {
		id: tx.subcategory_id,
		category_id: tx.category_id,
		name: tx.subcategory_name,
		icon: tx.subcategory_icon ?? 'default',
		sort_order: 0,
		created_at: new Date().toISOString()
	};
	onSubcategoryCreated(sub);
}

export function onDebtCreated(debt: Debt): void {
	if (!debt.is_settled) {
		prependRefCacheList('/api/v2/debts?settled=false', debt);
	} else {
		prependRefCacheList('/api/v2/debts?settled=true', debt);
	}
	refreshDebtsSummaryCache();
	ensureDebtorInCache(debt);
	refreshDebtorDetailCache(debt.debtor_id);
}

function ensureDebtorInCache(debt: Debt): void {
	if (!debt.debtor_id || !debt.debtor_name) return;
	const debtor: Debtor = {
		id: debt.debtor_id,
		name: debt.debtor_name,
		created_at: debt.created_at
	};
	const list = readRefCache<Debtor[]>(DEBTORS_PATH);
	if (list !== null && !list.some((row) => row.id === debtor.id)) {
		prependRefCacheList(DEBTORS_PATH, debtor);
	} else if (list === null) {
		publishRefCachePath(DEBTORS_PATH, [debtor]);
	}
	const meta = readRefCache<{ debtors: Debtor[] } & Record<string, unknown>>(UI_META_PATH);
	if (meta && !meta.debtors.some((row) => row.id === debtor.id)) {
		publishRefCachePath(UI_META_PATH, {
			...meta,
			debtors: [debtor, ...meta.debtors]
		});
	}
}

function ensureMerchantInCache(shop: Shop): void {
	const list = readRefCache<Shop[]>(MERCHANTS_PATH);
	if (list !== null && !list.some((row) => row.id === shop.id)) {
		prependRefCacheList(MERCHANTS_PATH, shop);
	} else if (list === null) {
		publishRefCachePath(MERCHANTS_PATH, [shop]);
	}
	const meta = readRefCache<{ shops?: Shop[] } & Record<string, unknown>>(UI_META_PATH);
	if (meta) {
		const shops = meta.shops ?? [];
		if (!shops.some((row) => row.id === shop.id)) {
			publishRefCachePath(UI_META_PATH, {
				...meta,
				shops: [shop, ...shops]
			});
		}
	}
}

function ensureTagInCache(tag: Tag): void {
	const list = readRefCache<Tag[]>(TAGS_PATH);
	if (list !== null && !list.some((row) => row.id === tag.id)) {
		prependRefCacheList(TAGS_PATH, tag);
	} else if (list === null) {
		publishRefCachePath(TAGS_PATH, [tag]);
	}
	const meta = readRefCache<{ tags?: Tag[] } & Record<string, unknown>>(UI_META_PATH);
	if (meta) {
		const tags = meta.tags ?? [];
		if (!tags.some((row) => row.id === tag.id)) {
			publishRefCachePath(UI_META_PATH, {
				...meta,
				tags: [tag, ...tags]
			});
		}
	}
}

function rowId(row: unknown): string | null {
	if (!row || typeof row !== 'object') return null;
	const id = (row as { id?: unknown }).id;
	return typeof id === 'string' ? id : null;
}

/** Replace `/api/v2/shops` with the list still on screen and drop `id` from ui/meta
 * and the stable offline catalog. The preserved snapshot is not filtered: the screen
 * list is written as-is. Unlock re-seeds from meta and the stable catalog, so the id
 * has to leave both or the next offline list brings the shop back.
 */
export function onMerchantDeleted(id: string, remaining: Shop[]): void {
	publishRefCachePath(MERCHANTS_PATH, remaining);
	const meta = readRefCacheActive<{ shops?: Shop[] } & Record<string, unknown>>(
		UI_META_PATH
	);
	if (meta && Array.isArray(meta.shops) && meta.shops.some((row) => row.id === id)) {
		publishRefCachePath(UI_META_PATH, {
			...meta,
			shops: meta.shops.filter((row) => row.id !== id)
		});
	}
	const stable = readStableOfflineCatalog();
	if (!stable || !Array.isArray(stable.shops)) return;
	if (!stable.shops.some((row) => rowId(row) === id)) return;
	persistStableOfflineCatalog({
		wallets: stable.wallets,
		expense_categories: stable.expense_categories,
		income_categories: stable.income_categories,
		shops: stable.shops.filter((row) => rowId(row) !== id),
		tags: stable.tags,
		debtors: stable.debtors,
		banks: stable.banks,
		transaction_templates: stable.transaction_templates
	});
}

/** Patch shops/tags ref-cache when a transaction creates or links them. */
export function ensureMerchantsTagsFromTransaction(
	tx: Transaction,
	opts?: { merchantName?: string; tagNames?: string[] }
): void {
	const createdAt = tx.created_at;
	if (tx.shop_id && (tx.shop_name || opts?.merchantName)) {
		ensureMerchantInCache({
			id: tx.shop_id,
			name: tx.shop_name || opts?.merchantName || '',
			icon: tx.shop_icon || 'default',
			created_at: createdAt
		});
	} else if (opts?.merchantName) {
		const existing = readRefCache<Shop[]>(MERCHANTS_PATH);
		const wanted = opts.merchantName.toLowerCase();
		const byName = existing?.find(
			(m) =>
				m.name.toLowerCase() === wanted ||
				(m.aliases ?? []).some((alias) => alias.toLowerCase() === wanted)
		);
		if (!byName) {
			ensureMerchantInCache({
				id: makeLocalKey(),
				name: opts.merchantName,
				icon: 'default',
				created_at: createdAt
			});
		}
	}
	for (const tag of tx.tags ?? []) {
		if (!tag.id && !tag.name) continue;
		if (tag.id) {
			ensureTagInCache({
				id: tag.id,
				name: tag.name,
				created_at: createdAt
			});
		}
	}
	for (const name of opts?.tagNames ?? []) {
		const trimmed = name.trim();
		if (!trimmed) continue;
		const existing = readRefCache<Tag[]>(TAGS_PATH);
		const byName = existing?.find((t) => t.name.toLowerCase() === trimmed.toLowerCase());
		if (!byName) {
			ensureTagInCache({
				id: makeLocalKey(),
				name: trimmed,
				created_at: createdAt
			});
		}
	}
}

export function onDebtUpdated(debt: Debt): void {
	const activePath = '/api/v2/debts?settled=false';
	const settledPath = '/api/v2/debts?settled=true';
	removeRefCacheListItem<Debt>(activePath, debt.id);
	removeRefCacheListItem<Debt>(settledPath, debt.id);
	if (debt.is_settled) {
		prependRefCacheList(settledPath, debt);
	} else {
		prependRefCacheList(activePath, debt);
	}
	refreshDebtsSummaryCache();
	refreshDebtorDetailCache(debt.debtor_id);
}

export function onDebtDeleted(id: string): void {
	const previous =
		readRefCache<Debt[]>('/api/v2/debts?settled=false')?.find((row) => row.id === id) ??
		readRefCache<Debt[]>('/api/v2/debts?settled=true')?.find((row) => row.id === id);
	removeRefCacheListItem<Debt>('/api/v2/debts?settled=false', id);
	removeRefCacheListItem<Debt>('/api/v2/debts?settled=true', id);
	refreshDebtsSummaryCache();
	if (previous?.debtor_id) refreshDebtorDetailCache(previous.debtor_id);
}

function refreshDebtsSummaryCache(): void {
	const summary = recomputeDebtsSummaryFromCache();
	if (summary) {
		publishRefCachePath('/api/v2/debts/summary', summary);
		return;
	}
	invalidateRefCache('/api/v2/debts/summary');
}

function refreshDebtorDetailCache(debtorId: string): void {
	if (!debtorId) return;
	const next = resolveDebtorDetailOffline(debtorId);
	if (next) publishRefCachePath(debtorDetailPath(debtorId), next);
}

/** Optimistic summary bump when exact totals are unknown offline. */
export function touchDebtsSummary(): void {
	refreshDebtsSummaryCache();
}

function toWalletRef(wallet: Wallet): UIMetaWalletRef {
	return {
		id: wallet.id,
		name: wallet.name,
		type: wallet.type,
		status: wallet.status,
		bank_id: wallet.bank_id ?? undefined
	};
}

function patchUIMetaWallets(mutator: (list: UIMetaWalletRef[]) => UIMetaWalletRef[]): void {
	const meta = readRefCache<{ wallets: UIMetaWalletRef[] } & Record<string, unknown>>(
		UI_META_PATH
	);
	if (!meta) return;
	publishRefCachePath(UI_META_PATH, {
		...meta,
		wallets: mutator([...meta.wallets])
	});
}

export function onWalletCreated(wallet: Wallet): void {
	prependRefCacheList(ACCOUNTS_ACTIVE, wallet);
	prependRefCacheList(ACCOUNTS_ALL, wallet);
	patchUIMetaWallets((list) => [
		toWalletRef(wallet),
		...list.filter((a) => a.id !== wallet.id)
	]);
	invalidateRefCache('/api/v2/dashboard');
}

export function onWalletUpdated(wallet: Wallet): void {
	replaceRefCacheListItem(ACCOUNTS_ACTIVE, wallet);
	replaceRefCacheListItem(ACCOUNTS_ARCHIVED, wallet);
	replaceRefCacheListItem(ACCOUNTS_ALL, wallet);
	if (wallet.status === 'archived') {
		removeRefCacheListItem<Wallet>(ACCOUNTS_ACTIVE, wallet.id);
		prependRefCacheList(ACCOUNTS_ARCHIVED, wallet);
	} else if (wallet.status === 'active') {
		removeRefCacheListItem<Wallet>(ACCOUNTS_ARCHIVED, wallet.id);
		const active = readRefCache<Wallet[]>(ACCOUNTS_ACTIVE);
		if (active && !active.some((a) => a.id === wallet.id)) {
			prependRefCacheList(ACCOUNTS_ACTIVE, wallet);
		}
	}
	patchUIMetaWallets((list) => {
		const ref = toWalletRef(wallet);
		const idx = list.findIndex((a) => a.id === wallet.id);
		if (idx >= 0) {
			const next = [...list];
			next[idx] = ref;
			return next;
		}
		return [ref, ...list];
	});
	invalidateRefCache('/api/v2/dashboard');
}

export function onWalletArchived(wallet: Wallet): void {
	removeRefCacheListItem<Wallet>(ACCOUNTS_ACTIVE, wallet.id);
	prependRefCacheList(ACCOUNTS_ARCHIVED, { ...wallet, status: 'archived' });
	replaceRefCacheListItem(ACCOUNTS_ALL, { ...wallet, status: 'archived' });
	patchUIMetaWallets((list) =>
		list.map((a) => (a.id === wallet.id ? { ...a, status: 'archived' as const } : a))
	);
	invalidateRefCache('/api/v2/dashboard');
}

export function onWalletUnarchived(wallet: Wallet): void {
	removeRefCacheListItem<Wallet>(ACCOUNTS_ARCHIVED, wallet.id);
	prependRefCacheList(ACCOUNTS_ACTIVE, { ...wallet, status: 'active' });
	replaceRefCacheListItem(ACCOUNTS_ALL, { ...wallet, status: 'active' });
	patchUIMetaWallets((list) =>
		list.map((a) => (a.id === wallet.id ? { ...a, status: 'active' as const } : a))
	);
	invalidateRefCache('/api/v2/dashboard');
}

export function onBudgetCreated(item: BudgetItem, month?: string): void {
	const m = month ?? item.month;
	if (m) {
		prependRefCacheList(`/api/v2/budgets?month=${encodeURIComponent(m)}`, item);
		invalidateRefCache(`/api/v2/budgets/summary?month=${encodeURIComponent(m)}`);
	}
	invalidateRefCache('/api/v2/budgets/summary');
}

export function onBudgetUpdated(item: BudgetItem, month?: string): void {
	const m = month ?? item.month;
	if (m) {
		replaceRefCacheListItem(`/api/v2/budgets?month=${encodeURIComponent(m)}`, item);
		invalidateRefCache(`/api/v2/budgets/summary?month=${encodeURIComponent(m)}`);
	}
	invalidateRefCache('/api/v2/budgets/summary');
}

export function onBudgetDeleted(id: string, month?: string): void {
	if (month) {
		removeRefCacheListItem<BudgetItem>(`/api/v2/budgets?month=${encodeURIComponent(month)}`, id);
		invalidateRefCache(`/api/v2/budgets/summary?month=${encodeURIComponent(month)}`);
	}
	invalidateRefCache('/api/v2/budgets/summary');
}

export function onCreditUpdated(credit: Credit): void {
	publishRefCachePath(creditDetailPath(credit.id), credit);
	// Never seed [this credit] as a full list when the list key is missing —
	// SWR/warm would treat a singleton as complete (manual sync used to be unable
	// to repair until force-network warm).
	const target = credit.status === 'closed' ? CREDITS_CLOSED : CREDITS_ACTIVE;
	const other = credit.status === 'closed' ? CREDITS_ACTIVE : CREDITS_CLOSED;
	if (readRefCache<Credit[]>(other) !== null) {
		removeRefCacheListItem<Credit>(other, credit.id);
	}
	if (readRefCache<Credit[]>(target) !== null) {
		removeRefCacheListItem<Credit>(target, credit.id);
		prependRefCacheList(target, credit);
	}
}

export function onCreditDeleted(id: string): void {
	invalidateRefCache(creditDetailPath(id));
	removeRefCacheListItem<Credit>(CREDITS_ACTIVE, id);
	removeRefCacheListItem<Credit>(CREDITS_CLOSED, id);
}

/** Pay/complete/delete payment may change balances — drop stale snapshots until next warm. */
export function touchBalancesAfterCreditMutation(): void {
	invalidateRefCache('/api/v2/dashboard');
	invalidateRefCache(ACCOUNTS_ACTIVE);
	invalidateRefCache(ACCOUNTS_ALL);
	invalidateRefCache(ACCOUNTS_ARCHIVED);
}

/** Online tx/transfer write — drop balance overlays so listWallets/home cannot enrich from pre-mutation dashboard.
 * Do not wipe `/transactions*` lists: home «Последние операции» then has no snapshot, warm
 * suppresses reload, and an offline follow-up GET is a cache miss (empty / «Загрузка…»).
 * Lists are patched via applyCachedTransactionUpsert/Deleted instead. */
export function touchLedgerAfterTransactionMutation(): void {
	touchBalancesAfterCreditMutation();
	// Detail/balance keys survive preserveAuthMe; prefix wipe also bumps cacheEpoch.
	invalidateRefCachePrefix('/api/v2/wallets/');
}

export function onRecurringCreated(item: RecurringOperation): void {
	prependRefCacheList(RECURRING_PATH, item);
}

export function onRecurringUpdated(item: RecurringOperation): void {
	replaceRefCacheListItem(RECURRING_PATH, item);
}

export function onRecurringDeleted(id: string): void {
	removeRefCacheListItem<RecurringOperation>(RECURRING_PATH, id);
}

function touchSubscriptionSummaryCache(): void {
	invalidateRefCachePrefix('/api/v2/subscriptions/summary');
}

export function onSubscriptionCreated(item: Subscription): void {
	prependRefCacheList(SUBSCRIPTIONS_PATH, item);
	touchSubscriptionSummaryCache();
}

export function onSubscriptionUpdated(item: Subscription): void {
	replaceRefCacheListItem(SUBSCRIPTIONS_PATH, item);
	touchSubscriptionSummaryCache();
}

export function onSubscriptionDeleted(id: string): void {
	removeRefCacheListItem<Subscription>(SUBSCRIPTIONS_PATH, id);
	touchSubscriptionSummaryCache();
}
