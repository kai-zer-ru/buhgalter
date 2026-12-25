import { writable } from 'svelte/store';
import type {
	Wallet,
	WalletBalanceSummary,
	Bank,
	Dashboard,
	UIMeta,
	UIMetaWalletRef
} from '$lib/api/client';
import { isDashboardRefPath, isDashboardShape, stableEqual } from '$lib/state-utils';

const REF_CACHE_VERSION = 'buhgalter.ref_cache.web.v1';

const REF_CACHE_SKIP = new Set([
	'/api/v2/health',
	// Bootstrap flag (registration_enabled) — must not serve a pre-mutation snapshot on /login.
	'/api/v2/setup/status',
	'/api/v2/sync/transaction-changes',
	// Live server build version — must not SWR-serve a pre-upgrade snapshot.
	'/api/v2/version/check'
]);

const memoryStore = new Map<string, string>();
const inflightRevalidate = new Map<string, Promise<void>>();
const lastRevalidatedAt = new Map<string, number>();
const revalidateTimers = new Map<string, ReturnType<typeof setTimeout>>();

/** Match Android: skip redundant background GET within this window when socket is down. */
export const REVALIDATE_COOLDOWN_MS = 60_000;
const REVALIDATE_DEFER_MS = 3_000;

let cacheUserId = '_anonymous';
/** Bumped on clear/invalidate so in-flight SWR revalidates don't rewrite stale data. */
let cacheEpoch = 0;

/** Wall time of last successful client mutation — ignore echo invalidate briefly. */
let lastLocalMutationAt = 0;
const LOCAL_MUTATION_ECHO_MS = 1_500;

/** True while WebSocket realtime channel is live (set from realtime.ts). */
let realtimeLiveFlag = false;

/** Bumped when a background revalidate writes new data — pages reload softly. */
export const refCacheTick = writable(0);

/** Path-aware notification after SWR revalidate. `path: '*'` = coarse realtime invalidate.
 *  Optional `paths` — targeted invalidate from WebSocket hint_paths. */
export const refCacheUpdate = writable<{ path: string; paths?: string[]; seq: number } | null>(
	null
);

export function setRefCacheUserId(userId: string | null): void {
	cacheUserId = userId || '_anonymous';
}

export function setRealtimeLive(live: boolean): void {
	realtimeLiveFlag = live;
}

export function isRealtimeLive(): boolean {
	return realtimeLiveFlag;
}

/** Call after a successful mutating API request from this tab. */
export function markLocalMutation(): void {
	lastLocalMutationAt = Date.now();
}

export function wasRecentLocalMutation(): boolean {
	return Date.now() - lastLocalMutationAt < LOCAL_MUTATION_ECHO_MS;
}

/** Coarse invalidate from WebSocket — drop SWR then soft-reload open screens.
 *  Empty `hint_paths` means full refresh; returning cached GETs under a live socket
 *  would freeze balances until F5. */
export function notifyRealtimeInvalidate(): void {
	clearRefCache();
	refCacheUpdate.set({ path: '*', seq: Date.now() });
	refCacheTick.update((n) => n + 1);
}

/** Targeted invalidate — only pages watching these API paths soft-reload. */
export function notifyRealtimeInvalidatePaths(paths: string[]): void {
	const cleaned = [...new Set(paths.map((p) => (p.split('?')[0] ?? p).trim()).filter(Boolean))];
	if (cleaned.length === 0) {
		notifyRealtimeInvalidate();
		return;
	}
	for (const path of cleaned) {
		invalidateRefCachePrefix(path);
	}
	refCacheUpdate.set({ path: cleaned[0]!, paths: cleaned, seq: Date.now() });
	refCacheTick.update((n) => n + 1);
}

function storageKey(path: string): string {
	return `${REF_CACHE_VERSION}::${cacheUserId}::${path}`;
}

function storageGet(key: string): string | null {
	if (typeof localStorage !== 'undefined') {
		try {
			return localStorage.getItem(key);
		} catch {
			// private mode / quota
		}
	}
	return memoryStore.get(key) ?? null;
}

function storageSet(key: string, value: string): void {
	if (typeof localStorage !== 'undefined') {
		try {
			localStorage.setItem(key, value);
			return;
		} catch {
			// quota — fall through to memory
		}
	}
	memoryStore.set(key, value);
}

function storageRemove(key: string): void {
	if (typeof localStorage !== 'undefined') {
		try {
			localStorage.removeItem(key);
		} catch {
			// ignore
		}
	}
	memoryStore.delete(key);
}

export function shouldPersistRefCache(path: string): boolean {
	const pathOnly = path.split('?')[0] ?? path;
	if (REF_CACHE_SKIP.has(pathOnly)) return false;
	if (!pathOnly.startsWith('/api/v2/')) return false;
	if (pathOnly.includes('/preview')) return false;
	if (pathOnly.includes('/import/jobs/')) return false;
	if (pathOnly.includes('/admin/backups/jobs/')) return false;
	if (pathOnly.includes('/restore/jobs/')) return false;
	if (pathOnly === '/api/v2/restore/ws') return false;
	if (pathOnly.includes('/receipts/scan-jobs/')) return false;
	if (pathOnly.startsWith('/api/v2/export')) return false;
	if (pathOnly.startsWith('/api/v2/version')) return false;
	if (pathOnly === '/api/v2/realtime') return false;
	return true;
}

/** POST /import/jobs only queues work; bust caches when the job finishes.
 * Auth endpoints do not change ledger data — soft-reload after logout would 401. */
export function shouldInvalidateRefCacheOnWrite(path: string): boolean {
	const pathOnly = path.split('?')[0] ?? path;
	if (pathOnly === '/api/v2/import/jobs') return false;
	if (pathOnly === '/api/v2/admin/backups/run') return false;
	if (pathOnly === '/api/v2/admin/backups/restore') return false;
	if (pathOnly === '/api/v2/setup/restore') return false;
	if (pathOnly === '/api/v2/receipts/scan-jobs') return false;
	if (pathOnly === '/api/v2/category-rules/evaluate') return false;
	if (pathOnly.startsWith('/api/v2/auth/')) return false;
	return true;
}

export function isStaleFetchError(err: unknown): boolean {
	if (err instanceof OfflineCacheMissError) return true;
	if (err instanceof TypeError) return true;
	if (err && typeof err === 'object' && 'status' in err) {
		const status = Number((err as { status: number }).status);
		return status === 0 || status === 408 || status === 502 || status === 503 || status === 504;
	}
	return false;
}

export function readRefCache<T>(path: string): T | null {
	const raw = storageGet(storageKey(path));
	if (!raw) return null;
	try {
		return JSON.parse(raw) as T;
	} catch {
		return null;
	}
}

export function refCacheReady(path: string): boolean {
	return readRefCache(path) !== null;
}

export function refCacheReadyAny(paths: string[]): boolean {
	return paths.some(refCacheReady);
}

/** Write cache. Returns false when payload matches existing (no disk/UI churn). */
export function writeRefCache<T>(path: string, value: T): boolean {
	try {
		const key = storageKey(path);
		const prevRaw = memoryStore.get(key) ?? storageGet(key);
		const nextRaw = JSON.stringify(value);
		const isDash = isDashboardRefPath(path) && isDashboardShape(value);
		if (prevRaw === nextRaw) {
			// Still sync sibling wallet caches — they may lag behind an unchanged dashboard blob.
			if (isDash) patchWalletListCachesFromDashboard(value as Dashboard);
			return false;
		}
		if (isDashboardRefPath(path) && prevRaw !== null) {
			try {
				const prev = JSON.parse(prevRaw) as unknown;
				if (isDashboardShape(prev) && isDashboardShape(value) && stableEqual(prev, value)) {
					if (isDash) patchWalletListCachesFromDashboard(value as Dashboard);
					return false;
				}
			} catch {
				// fall through to write
			}
		}
		storageSet(key, nextRaw);
		memoryStore.set(key, nextRaw);
		if (isDash) {
			patchWalletListCachesFromDashboard(value as Dashboard);
		}
		return true;
	} catch {
		return false;
	}
}

/** Store the shops list still on screen.
 * DELETE already ran clearRefCache, so `/api/v2/shops` is empty: filtering that
 * snapshot would persist nothing, and a dropped connection would list zero shops.
 */
export function writeMerchantsRefSnapshot<T>(shops: T[]): void {
	writeRefCache('/api/v2/shops', shops);
}

export function invalidateRefCache(path: string): void {
	storageRemove(storageKey(path));
}

export function invalidateRefCachePrefix(pathPrefix: string): void {
	cacheEpoch++;
	const needle = `::${pathPrefix}`;
	const prefix = `${REF_CACHE_VERSION}::`;
	if (typeof localStorage !== 'undefined') {
		try {
			const keys: string[] = [];
			for (let i = 0; i < localStorage.length; i++) {
				const key = localStorage.key(i);
				if (key?.startsWith(prefix) && key.includes(needle)) keys.push(key);
			}
			for (const key of keys) localStorage.removeItem(key);
		} catch {
			// ignore
		}
	}
	for (const key of [...memoryStore.keys()]) {
		if (key.startsWith(prefix) && key.includes(needle)) memoryStore.delete(key);
	}
}

/** Drop preserved offline dictionary cache entries touched by a write (see clearRefCache preserveAuthMe). */
export function invalidateRefCacheAfterWrite(apiPath: string): void {
	const pathOnly = apiPath.split('?')[0] ?? apiPath;
	if (pathOnly.startsWith('/api/v2/categories') || pathOnly.startsWith('/api/v2/subcategories')) {
		invalidateRefCachePrefix('/api/v2/categories');
		return;
	}
	if (
		pathOnly.startsWith('/api/v2/wallets') ||
		pathOnly.startsWith('/api/v2/transactions') ||
		pathOnly.startsWith('/api/v2/transfers')
	) {
		invalidateRefCachePrefix('/api/v2/wallets');
		invalidateRefCachePrefix('/api/v2/transactions');
		invalidateRefCache('/api/v2/dashboard');
		return;
	}
	if (pathOnly.startsWith('/api/v2/shops')) {
		invalidateRefCachePrefix('/api/v2/shops');
		return;
	}
	if (pathOnly.startsWith('/api/v2/tags')) {
		invalidateRefCachePrefix('/api/v2/tags');
		return;
	}
	if (pathOnly.startsWith('/api/v2/debtors')) {
		invalidateRefCachePrefix('/api/v2/debtors');
		return;
	}
	if (pathOnly.startsWith('/api/v2/transaction-templates')) {
		invalidateRefCachePrefix('/api/v2/transaction-templates');
	}
}

export class OfflineCacheMissError extends Error {
	constructor(path: string) {
		super(`No cached data for ${path}`);
		this.name = 'OfflineCacheMissError';
	}
}

function notifyRefCacheUpdated(path: string): void {
	refCacheUpdate.set({ path, seq: Date.now() });
	refCacheTick.update((n) => n + 1);
}

function scheduleRevalidate<T>(path: string, fetcher: () => Promise<T>): void {
	if (realtimeLiveFlag) return;
	if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
	if (inflightRevalidate.has(path)) return;

	const last = lastRevalidatedAt.get(path) ?? 0;
	if (Date.now() - last < REVALIDATE_COOLDOWN_MS) return;

	const existing = revalidateTimers.get(path);
	if (existing !== undefined) clearTimeout(existing);

	const epoch = cacheEpoch;
	const timer = setTimeout(() => {
		revalidateTimers.delete(path);
		if (realtimeLiveFlag) return;
		if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
		if (inflightRevalidate.has(path)) return;

		const job = (async () => {
			try {
				const value = await fetcher();
				if (epoch !== cacheEpoch) return;
				lastRevalidatedAt.set(path, Date.now());
				if (writeRefCache(path, value)) {
					notifyRefCacheUpdated(path);
				}
			} catch {
				// background refresh failed — keep stale on screen
			} finally {
				inflightRevalidate.delete(path);
			}
		})();
		inflightRevalidate.set(path, job);
	}, REVALIDATE_DEFER_MS);

	revalidateTimers.set(path, timer);
}

function dashboardCacheMissingWalletCurrency(value: unknown): boolean {
	if (!isDashboardShape(value)) return false;
	const wallets = (value as Dashboard).wallets;
	if (!wallets?.length) return false;
	return wallets.some((acc) => !acc.currency);
}

export async function fetchWithRefCache<T>(path: string, fetcher: () => Promise<T>): Promise<T> {
	const cached = readRefCache<T>(path);
	if (cached !== null && !dashboardCacheMissingWalletCurrency(cached)) {
		scheduleRevalidate(path, fetcher);
		return cached;
	}

	try {
		// Never return a body fetched under a superseded epoch (pre-mutation snapshot).
		for (let attempt = 0; attempt < 8; attempt++) {
			const epoch = cacheEpoch;
			const value = await fetcher();
			if (epoch === cacheEpoch) {
				writeRefCache(path, value);
				return value;
			}
		}
		throw new Error(`ref-cache: epoch churn while fetching ${path}`);
	} catch (err) {
		if (isStaleFetchError(err)) {
			const stale = readRefCache<T>(path);
			if (stale !== null) return stale;
		}
		throw err;
	}
}

export function clearRefCache(opts?: { preserveAuthMe?: boolean }): void {
	cacheEpoch++;
	const preserveAuthMe = opts?.preserveAuthMe === true;
	const prefix = `${REF_CACHE_VERSION}::`;
	if (typeof localStorage !== 'undefined') {
		try {
			const keys: string[] = [];
			for (let i = 0; i < localStorage.length; i++) {
				const key = localStorage.key(i);
				if (key?.startsWith(prefix)) keys.push(key);
			}
			for (const key of keys) {
				if (preserveAuthMe && isPreservedOfflineRefKey(key)) continue;
				localStorage.removeItem(key);
			}
		} catch {
			// ignore
		}
	}
	for (const key of [...memoryStore.keys()]) {
		if (!key.startsWith(prefix)) continue;
		if (preserveAuthMe && isPreservedOfflineRefKey(key)) continue;
		memoryStore.delete(key);
	}
	inflightRevalidate.clear();
	for (const timer of revalidateTimers.values()) clearTimeout(timer);
	revalidateTimers.clear();
	lastRevalidatedAt.clear();
	// Do not seed /api/v2/wallets* from ui/meta here. Meta refs have no balances (0.00);
	// writing them into SWR while realtime is live skips revalidate and freezes the wallets UI.
	// Offline forms still fall back via readWalletsFromOfflineCache → ui/meta.
}

export function resetRefCacheForTests(): void {
	clearRefCache();
	memoryStore.clear();
	inflightRevalidate.clear();
	for (const timer of revalidateTimers.values()) clearTimeout(timer);
	revalidateTimers.clear();
	lastRevalidatedAt.clear();
	refCacheTick.set(0);
	refCacheUpdate.set(null);
	cacheUserId = '_anonymous';
	cacheEpoch = 0;
	lastLocalMutationAt = 0;
	realtimeLiveFlag = false;
}

const UI_META_PATH = '/api/v2/ui/meta';

function pathFromStorageKey(key: string): string {
	const parts = key.split('::');
	return parts.length >= 3 ? parts.slice(2).join('::') : '';
}

export function isPreservedOfflineRefPath(path: string): boolean {
	const pathOnly = path.split('?')[0] ?? path;
	if (pathOnly === UI_META_PATH) return true;
	if (pathOnly === '/api/v2/categories') return true;
	if (pathOnly === '/api/v2/shops') return true;
	if (pathOnly === '/api/v2/tags') return true;
	if (pathOnly === '/api/v2/banks') return true;
	if (pathOnly === '/api/v2/currencies') return true;
	if (pathOnly === '/api/v2/debtors') return true;
	if (pathOnly === '/api/v2/transaction-templates') return true;
	if (pathOnly === '/api/v2/wallets') return true;
	return /^\/api\/v1\/categories\/[^/]+\/subcategories$/.test(pathOnly);
}

function isPreservedOfflineRefKey(key: string): boolean {
	return isPreservedOfflineRefPath(pathFromStorageKey(key));
}

export function categoriesRefPath(type?: 'income' | 'expense'): string {
	const q = type ? `?type=${type}` : '';
	return `/api/v2/categories${q}`;
}

export function seedCategoriesFromUIMeta(meta: {
	expense_categories: unknown[];
	income_categories: unknown[];
}): void {
	writeRefCache(categoriesRefPath('expense'), meta.expense_categories);
	writeRefCache(categoriesRefPath('income'), meta.income_categories);
	writeRefCache(categoriesRefPath(), [...meta.expense_categories, ...meta.income_categories]);
}

export function readCategoriesFromUIMetaCache<T>(type?: 'income' | 'expense'): T[] | null {
	const meta = readRefCache<{
		expense_categories: T[];
		income_categories: T[];
	}>(UI_META_PATH);
	if (!meta) return null;
	if (type === 'expense') return meta.expense_categories;
	if (type === 'income') return meta.income_categories;
	return [...meta.expense_categories, ...meta.income_categories];
}

function isNonEmptyList<T>(value: T[] | null | undefined): value is T[] {
	return Array.isArray(value) && value.length > 0;
}

export function readCategoriesFromOfflineCache<T>(type?: 'income' | 'expense'): T[] | null {
	const fromList = readRefCache<T[]>(categoriesRefPath(type));
	if (isNonEmptyList(fromList)) return fromList;

	if (type) {
		const all = readRefCache<Array<{ type?: string }>>(categoriesRefPath());
		if (isNonEmptyList(all)) {
			const filtered = all.filter((row) => row.type === type) as T[];
			if (isNonEmptyList(filtered)) return filtered;
		}
	}

	return readCategoriesFromUIMetaCache<T>(type);
}

export function walletsRefPath(status?: 'active' | 'archived' | 'deleted'): string {
	const q = status ? `?status=${status}` : '';
	return `/api/v2/wallets${q}`;
}

function walletFromBalanceSummary(summary: WalletBalanceSummary): Wallet {
	return {
		id: summary.id,
		name: summary.name,
		type: summary.type,
		bank_id: null,
		bank_icon: summary.bank_icon ?? null,
		initial_balance: summary.balance,
		balance: summary.balance,
		balance_display: summary.balance_display,
		credit_limit: summary.credit_limit ?? null,
		credit_limit_display: summary.credit_limit_display ?? null,
		payment_wallet_id: null,
		auto_topup_enabled: summary.auto_topup_enabled ?? false,
		auto_topup_threshold: summary.auto_topup_threshold ?? null,
		auto_topup_threshold_display: summary.auto_topup_threshold_display ?? null,
		auto_topup_target: summary.auto_topup_target ?? null,
		auto_topup_target_display: summary.auto_topup_target_display ?? null,
		auto_topup_source_wallet_id: summary.auto_topup_source_wallet_id ?? null,
		status: 'active',
		is_primary: summary.is_primary,
		scope: summary.scope,
		created_at: '',
		updated_at: ''
	};
}

function walletFromUIMetaRef(
	ref: UIMetaWalletRef,
	banks: readonly Bank[],
	summary?: WalletBalanceSummary
): Wallet {
	const bank = ref.bank_id ? banks.find((b) => b.id === ref.bank_id) : undefined;
	if (summary) {
		return {
			...walletFromBalanceSummary(summary),
			name: ref.name,
			type: ref.type,
			bank_id: ref.bank_id ?? null,
			bank_name: bank?.name ?? null,
			status: ref.status
		};
	}
	return {
		id: ref.id,
		name: ref.name,
		type: ref.type,
		bank_id: ref.bank_id ?? null,
		bank_name: bank?.name ?? null,
		bank_icon: bank?.icon_path ?? null,
		initial_balance: 0,
		balance: 0,
		balance_display: '0.00',
		credit_limit: null,
		credit_limit_display: null,
		payment_wallet_id: null,
		auto_topup_enabled: false,
		auto_topup_threshold: null,
		auto_topup_threshold_display: null,
		auto_topup_target: null,
		auto_topup_target_display: null,
		auto_topup_source_wallet_id: null,
		status: ref.status,
		is_primary: false,
		created_at: '',
		updated_at: ''
	};
}

export function seedDictionariesFromUIMeta(meta: {
	expense_categories: unknown[];
	income_categories: unknown[];
	wallets?: UIMetaWalletRef[];
	banks?: unknown[];
	shops?: unknown[];
	tags?: unknown[];
	transaction_templates?: unknown[];
	debtors?: unknown[];
}): void {
	seedCategoriesFromUIMeta(meta);
	if (meta.banks !== undefined) writeRefCache('/api/v2/banks', meta.banks);
	if (meta.shops !== undefined) writeRefCache('/api/v2/shops', meta.shops);
	if (meta.tags !== undefined) writeRefCache('/api/v2/tags', meta.tags);
	if (meta.transaction_templates !== undefined) {
		writeRefCache('/api/v2/transaction-templates', meta.transaction_templates);
	}
	if (meta.debtors !== undefined) writeRefCache('/api/v2/debtors', meta.debtors);
	// wallets: do not seed into SWR (balances live only on GET /wallets and dashboard)
}

/** Overlay cached dashboard balances onto wallet rows (single source of truth). */
export function enrichWalletsWithCachedBalances(
	wallets: Wallet[],
	dashboard?: Dashboard | null
): Wallet[] {
	const dash = dashboard ?? readRefCache<Dashboard>('/api/v2/dashboard');
	if (!dash?.wallets?.length) return wallets;
	const summaryById = new Map(dash.wallets.map((row) => [row.id, row]));
	return wallets.map((acc) => applyBalanceSummary(acc, summaryById.get(acc.id)));
}

function mergeDashboardWalletsIntoList(
	rows: Wallet[],
	dashboard: Dashboard,
	path: string
): Wallet[] {
	const enriched = enrichWalletsWithCachedBalances(rows, dashboard);
	if (path.includes('status=archived') || path.includes('status=deleted')) return enriched;
	const have = new Set(enriched.map((acc) => acc.id));
	const extra = dashboard.wallets
		.filter((row) => !have.has(row.id))
		.map((row) => walletFromBalanceSummary(row));
	return extra.length ? [...enriched, ...extra] : enriched;
}

/** @deprecated Use enrichWalletsWithCachedBalances */
export const mergeWalletsWithDashboard = enrichWalletsWithCachedBalances;

export function enrichWalletWithCachedBalances(
	wallet: Wallet,
	dashboard?: Dashboard | null
): Wallet {
	const dash = dashboard ?? readRefCache<Dashboard>('/api/v2/dashboard');
	const summary = dash?.wallets.find((row) => row.id === wallet.id);
	return summary ? applyBalanceSummary(wallet, summary) : wallet;
}

function applyBalanceSummary(wallet: Wallet, summary?: WalletBalanceSummary): Wallet {
	if (!summary) return wallet;
	return {
		...wallet,
		balance: summary.balance,
		balance_display: summary.balance_display,
		is_primary: summary.is_primary ?? wallet.is_primary,
		credit_limit: summary.credit_limit ?? wallet.credit_limit,
		credit_limit_display: summary.credit_limit_display ?? wallet.credit_limit_display,
		auto_topup_enabled: summary.auto_topup_enabled ?? wallet.auto_topup_enabled,
		auto_topup_threshold: summary.auto_topup_threshold ?? wallet.auto_topup_threshold,
		auto_topup_threshold_display:
			summary.auto_topup_threshold_display ?? wallet.auto_topup_threshold_display,
		auto_topup_target: summary.auto_topup_target ?? wallet.auto_topup_target,
		auto_topup_target_display:
			summary.auto_topup_target_display ?? wallet.auto_topup_target_display,
		auto_topup_source_wallet_id:
			summary.auto_topup_source_wallet_id ?? wallet.auto_topup_source_wallet_id,
		currency: summary.currency ?? wallet.currency
	};
}

/** Keep `/wallets*` and `/balance` in sync when dashboard is refreshed. */
export function patchWalletListCachesFromDashboard(dashboard: Dashboard): void {
	if (!dashboard.wallets?.length) return;
	const paths = [
		'/api/v2/wallets',
		'/api/v2/wallets?status=active',
		'/api/v2/wallets?status=archived',
		'/api/v2/wallets?status=deleted'
	] as const;
	for (const path of paths) {
		const rows = readRefCache<Wallet[]>(path);
		if (!isNonEmptyList(rows)) continue;
		writeRefCache(path, mergeDashboardWalletsIntoList(rows, dashboard, path));
	}
	for (const summary of dashboard.wallets) {
		const acc = readRefCache<Wallet>(`/api/v2/wallets/${summary.id}`);
		if (acc) {
			writeRefCache(`/api/v2/wallets/${summary.id}`, applyBalanceSummary(acc, summary));
		}
		writeRefCache(`/api/v2/wallets/${summary.id}/balance`, summary);
	}
}

/** Paths whose stale SWR freezes balances while the realtime socket skips revalidate. */
export const LEDGER_BALANCE_HINT_PATHS = [
	'/api/v2/dashboard',
	'/api/v2/wallets',
	'/api/v2/wallets/summary',
	'/api/v2/transactions',
	'/api/v2/budgets'
] as const;

export function readWalletsFromOfflineCache(
	status?: 'active' | 'archived' | 'deleted'
): Wallet[] | null {
	const path = walletsRefPath(status);
	const direct = readRefCache<Wallet[]>(path);
	if (isNonEmptyList(direct)) return enrichWalletsWithCachedBalances(direct);

	const all = readRefCache<Wallet[]>('/api/v2/wallets');
	if (isNonEmptyList(all)) {
		const filtered = status ? all.filter((row) => row.status === status) : all;
		if (isNonEmptyList(filtered)) return enrichWalletsWithCachedBalances(filtered);
	}

	if (!status || status === 'active') {
		const dash = readRefCache<Dashboard>('/api/v2/dashboard');
		if (isNonEmptyList(dash?.wallets)) {
			return dash.wallets.map((row) => walletFromBalanceSummary(row));
		}
	}

	const meta = readRefCache<UIMeta>(UI_META_PATH);
	if (!meta?.wallets?.length) return null;
	const dash = readRefCache<Dashboard>('/api/v2/dashboard');
	const summaryById = new Map((dash?.wallets ?? []).map((row) => [row.id, row]));
	let refs = meta.wallets;
	if (status) refs = refs.filter((row) => row.status === status);
	if (!refs.length) return null;
	return enrichWalletsWithCachedBalances(
		refs.map((ref) => walletFromUIMetaRef(ref, meta.banks, summaryById.get(ref.id)))
	);
}
