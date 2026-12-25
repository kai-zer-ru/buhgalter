import { get } from 'svelte/store';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
	clearRefCache,
	dashboardSnapshotSeq,
	fetchWithRefCache,
	readRefCache,
	refCacheReady,
	refCacheTick,
	refCacheUpdate,
	resetRefCacheForTests,
	runWithForcedRefCacheNetwork,
	runWithSuppressedRefCacheNotifications,
	setWarmRefCacheActive,
	shouldInvalidateRefCacheOnWrite,
	shouldPersistRefCache,
	writeRefCache
} from './ref-cache';
import * as connectivity from './server-connectivity';

let currentServerUrl = 'http://test.local:8765';

vi.mock('$lib/platform/server-url', () => ({
	getServerUrl: () => currentServerUrl
}));

vi.mock('$lib/platform/server-profile', () => ({
	getServerProfile: () => ({
		lanUrl: 'http://lan.local:8765',
		remoteUrl: 'http://test.local:8765',
		homeSsids: [],
		lanFallbackRemote: false,
		trustedOrigins: []
	})
}));

describe('shouldPersistRefCache', () => {
	it('caches credit detail and list paths; skips health, setup/status, version/check', () => {
		expect(shouldPersistRefCache('/api/v2/credits/abc-123')).toBe(true);
		expect(shouldPersistRefCache('/api/v2/credits?status=active')).toBe(true);
		expect(shouldPersistRefCache('/api/v2/credits/abc-123/payments')).toBe(true);
		expect(shouldPersistRefCache('/api/v2/banks')).toBe(true);
		expect(shouldPersistRefCache('/api/v2/health')).toBe(false);
		expect(shouldPersistRefCache('/api/v2/setup/status')).toBe(false);
		expect(shouldPersistRefCache('/api/v2/version/check')).toBe(false);
		expect(shouldPersistRefCache('/api/v2/receipts/scan-jobs/abc')).toBe(false);
		expect(shouldPersistRefCache('/api/v2/admin/backups/jobs/abc')).toBe(false);
		expect(shouldPersistRefCache('/api/v2/restore/jobs/abc')).toBe(false);
	});
});

describe('shouldInvalidateRefCacheOnWrite', () => {
	it('does not bust cache when queuing a background import job', () => {
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/import/jobs')).toBe(false);
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/admin/backups/run')).toBe(false);
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/admin/backups/restore')).toBe(false);
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/import')).toBe(true);
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/transactions')).toBe(true);
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/category-rules/evaluate')).toBe(false);
	});

	it('does not soft-reload after auth endpoints (logout must not 401 open screens)', () => {
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/auth/logout')).toBe(false);
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/auth/login')).toBe(false);
		expect(shouldInvalidateRefCacheOnWrite('/api/v2/auth/register')).toBe(false);
	});
});

describe('fetchWithRefCache SWR', () => {
	beforeEach(() => {
		resetRefCacheForTests();
		currentServerUrl = 'http://test.local:8765';
		vi.spyOn(connectivity, 'isServerOfflineMode').mockReturnValue(false);
		vi.spyOn(connectivity, 'markServerOnline').mockImplementation(() => {});
		vi.spyOn(connectivity, 'markServerOffline').mockImplementation(() => {});
	});

	afterEach(() => {
		vi.restoreAllMocks();
	});

	it('returns cached data immediately when online and revalidates in background', async () => {
		writeRefCache('/api/v2/dashboard', { total_balance: 100 });
		let resolveFetch!: (value: { total_balance: number }) => void;
		const fetcher = vi.fn(
			() =>
				new Promise<{ total_balance: number }>((resolve) => {
					resolveFetch = resolve;
				})
		);

		const first = await fetchWithRefCache('/api/v2/dashboard', fetcher);
		expect(first).toEqual({ total_balance: 100 });
		await vi.waitFor(() => expect(fetcher).toHaveBeenCalledOnce());

		resolveFetch({ total_balance: 200 });
		await vi.waitFor(() =>
			expect(readRefCache('/api/v2/dashboard')).toEqual({ total_balance: 200 })
		);
	});

	it('family membership is network-first online (left on web → phone sees it)', async () => {
		writeRefCache('/api/v2/family/me', { family: { id: 'h1' } });
		const fetcher = vi.fn().mockResolvedValue({ family: null });
		await expect(fetchWithRefCache('/api/v2/family/me', fetcher)).resolves.toEqual({
			family: null
		});
		expect(fetcher).toHaveBeenCalledOnce();
		expect(readRefCache('/api/v2/family/me')).toEqual({ family: null });
	});

	it('family invites are network-first online (accepted invite disappears)', async () => {
		writeRefCache('/api/v2/family/me/invites', [{ id: 'i1' }]);
		const fetcher = vi.fn().mockResolvedValue([]);
		await expect(fetchWithRefCache('/api/v2/family/me/invites', fetcher)).resolves.toEqual([]);
		expect(fetcher).toHaveBeenCalledOnce();
	});

	it('family membership falls back to cache on connection error', async () => {
		writeRefCache('/api/v2/family/me', { family: { id: 'h1' } });
		const fetcher = vi.fn().mockRejectedValue(Object.assign(new Error('x'), { status: 503 }));
		await expect(fetchWithRefCache('/api/v2/family/me', fetcher)).resolves.toEqual({
			family: { id: 'h1' }
		});
	});

	it('does not rewrite cache or notify when revalidate payload is identical', async () => {
		const dash = {
			total_balance: 100,
			wallets: [],
			debts_summary: { i_owe: 0 },
			recent_transactions: []
		};
		writeRefCache('/api/v2/dashboard', dash);
		let notified = false;
		let ignoreInitial = true;
		const unsub = refCacheUpdate.subscribe((v) => {
			if (ignoreInitial) return;
			if (v?.path === '/api/v2/dashboard') notified = true;
		});
		ignoreInitial = false;

		let resolveFetch!: (value: typeof dash) => void;
		const fetcher = vi.fn(
			() =>
				new Promise<typeof dash>((resolve) => {
					resolveFetch = resolve;
				})
		);
		await fetchWithRefCache('/api/v2/dashboard', fetcher);
		await vi.waitFor(() => expect(fetcher).toHaveBeenCalledOnce());
		resolveFetch({ ...dash });
		await vi.waitFor(() => expect(fetcher.mock.results[0]?.type).toBe('return'));
		await Promise.resolve();
		await Promise.resolve();
		expect(notified).toBe(false);
		expect(readRefCache('/api/v2/dashboard')).toEqual(dash);
		unsub();
	});

	it('skips write when only dashboard *_display fields differ', async () => {
		const prev = {
			total_balance: 50,
			total_forecast: 50,
			wallets: [{ id: 'a1', balance: 50, balance_display: '50,00 ₽' }],
			debts_summary: { i_owe: 0 },
			recent_transactions: []
		};
		writeRefCache('/api/v2/dashboard', prev);
		expect(
			writeRefCache('/api/v2/dashboard', {
				...prev,
				wallets: [{ id: 'a1', balance: 50, balance_display: '50.00 RUB' }]
			})
		).toBe(false);
		expect(readRefCache('/api/v2/dashboard')).toEqual(prev);
	});

	it('emits refCacheUpdate with path when background revalidate changes data', async () => {
		writeRefCache('/api/v2/wallets', [{ id: 'a1' }]);
		let last: { path: string; seq: number } | null = null;
		const unsub = refCacheUpdate.subscribe((v) => (last = v));

		await fetchWithRefCache('/api/v2/wallets', async () => [{ id: 'a1' }, { id: 'a2' }]);
		await vi.waitFor(() => expect(last?.path).toBe('/api/v2/wallets'));
		unsub();
	});

	it('emits refCacheUpdate when background revalidate changes data', async () => {
		writeRefCache('/api/v2/wallets', [{ id: 'a1' }]);
		let tick = 0;
		const unsub = refCacheTick.subscribe((n) => (tick = n));

		await fetchWithRefCache('/api/v2/wallets', async () => [{ id: 'a1' }, { id: 'a2' }]);
		await vi.waitFor(() => expect(tick).toBe(0));
		unsub();
	});

	it('blocks on network when cache is empty', async () => {
		const fetcher = vi.fn().mockResolvedValue({ ok: true });
		const value = await fetchWithRefCache('/api/v2/dashboard', fetcher);
		expect(value).toEqual({ ok: true });
		expect(fetcher).toHaveBeenCalledOnce();
		expect(refCacheReady('/api/v2/dashboard')).toBe(true);
	});

	it('serves cache only when offline mode', async () => {
		vi.spyOn(connectivity, 'isServerOfflineMode').mockReturnValue(true);
		writeRefCache('/api/v2/credits?status=active', [{ id: 'c1' }]);
		const fetcher = vi.fn();

		const value = await fetchWithRefCache('/api/v2/credits?status=active', fetcher);
		expect(value).toEqual([{ id: 'c1' }]);
		expect(fetcher).not.toHaveBeenCalled();
	});

	it('serves credit detail from cache when offline', async () => {
		vi.spyOn(connectivity, 'isServerOfflineMode').mockReturnValue(true);
		const detail = { id: 'c1', schedule: [{ id: 'p1', amount: 100 }] };
		writeRefCache('/api/v2/credits/c1', detail);
		const fetcher = vi.fn();

		const value = await fetchWithRefCache('/api/v2/credits/c1', fetcher);
		expect(value).toEqual(detail);
		expect(fetcher).not.toHaveBeenCalled();
	});

	it('forced network refresh overwrites a poisoned list cache', async () => {
		writeRefCache('/api/v2/credits?status=active', [{ id: 'c1' }]);
		const fetcher = vi.fn().mockResolvedValue([{ id: 'c1' }, { id: 'c2' }]);

		const value = await runWithForcedRefCacheNetwork(() =>
			fetchWithRefCache('/api/v2/credits?status=active', fetcher)
		);

		expect(fetcher).toHaveBeenCalledOnce();
		expect(value).toEqual([{ id: 'c1' }, { id: 'c2' }]);
		expect(readRefCache('/api/v2/credits?status=active')).toEqual([{ id: 'c1' }, { id: 'c2' }]);
	});

	it('clearRefCache discards in-flight stale body and retries network', async () => {
		const resolvers: Array<(value: unknown) => void> = [];
		const fetcher = vi.fn(
			() =>
				new Promise<unknown>((resolve) => {
					resolvers.push(resolve);
				})
		);

		const inflight = fetchWithRefCache('/api/v2/transactions', fetcher);
		clearRefCache();
		resolvers[0]!([{ id: 'stale' }]);
		await Promise.resolve();
		expect(fetcher).toHaveBeenCalledTimes(2);
		resolvers[1]!([{ id: 'fresh' }]);
		await expect(inflight).resolves.toEqual([{ id: 'fresh' }]);
		expect(readRefCache('/api/v2/transactions')).toEqual([{ id: 'fresh' }]);
	});

	it('clearRefCache resets SWR cooldown so a list can refetch after a write', async () => {
		const path = '/api/v2/credits?status=active';
		writeRefCache(path, [{ id: 'c1' }]);
		const first = vi.fn().mockResolvedValue([{ id: 'c1' }]);
		await fetchWithRefCache(path, first);
		await vi.waitFor(() => expect(first).toHaveBeenCalledOnce());

		const blocked = vi.fn().mockResolvedValue([{ id: 'c1' }, { id: 'c2' }]);
		await fetchWithRefCache(path, blocked);
		await new Promise((r) => setTimeout(r, 20));
		expect(blocked).not.toHaveBeenCalled();

		clearRefCache();
		writeRefCache(path, [{ id: 'c1' }]);
		const afterClear = vi.fn().mockResolvedValue([{ id: 'c1' }, { id: 'c2' }]);
		await fetchWithRefCache(path, afterClear);
		await vi.waitFor(() => expect(afterClear).toHaveBeenCalledOnce());
		await vi.waitFor(() => expect(readRefCache(path)).toEqual([{ id: 'c1' }, { id: 'c2' }]));
	});

	it('reuses cached data from another configured origin after active url switch', async () => {
		currentServerUrl = 'http://lan.local:8765';
		const cached = { total_balance: 321 };
		writeRefCache('/api/v2/dashboard', cached);

		currentServerUrl = 'http://test.local:8765';
		expect(readRefCache('/api/v2/dashboard')).toEqual(cached);
		expect(refCacheReady('/api/v2/dashboard')).toBe(true);
	});
});

describe('clearRefCache preserveAuthMe', () => {
	beforeEach(() => {
		resetRefCacheForTests();
	});

	it('keeps /auth/me, wallet lists and section snapshots when preserveAuthMe is set', async () => {
		const { clearRefCache, readRefCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/auth/me', { id: 'u1' });
		writeRefCache('/api/v2/wallets', [{ id: 'a1' }]);
		writeRefCache('/api/v2/wallets?status=active', [{ id: 'a1' }]);
		writeRefCache('/api/v2/dashboard', { total: 1 });
		writeRefCache('/api/v2/debtors/d1', { id: 'd1', name: 'Иван' });
		clearRefCache({ preserveAuthMe: true });
		expect(readRefCache('/api/v2/auth/me')).toEqual({ id: 'u1' });
		expect(readRefCache('/api/v2/wallets')).toEqual([{ id: 'a1' }]);
		expect(readRefCache('/api/v2/wallets?status=active')).toEqual([{ id: 'a1' }]);
		expect(readRefCache('/api/v2/dashboard')).toEqual({ total: 1 });
		expect(readRefCache('/api/v2/debtors/d1')).toEqual({ id: 'd1', name: 'Иван' });
	});

	it('forces the next online GET after a mutation clear instead of serving SWR', async () => {
		const { clearRefCache, fetchWithRefCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/dashboard', { total: 1 });
		clearRefCache({ preserveAuthMe: true });
		const fetcher = vi.fn().mockResolvedValue({ total: 2 });
		await expect(fetchWithRefCache('/api/v2/dashboard', fetcher)).resolves.toEqual({ total: 2 });
		expect(fetcher).toHaveBeenCalledOnce();
	});

	it('preserveAuthMe clear discards in-flight force GET and retries', async () => {
		const { clearRefCache, fetchWithRefCache, readRefCache, writeRefCache } =
			await import('./ref-cache');
		writeRefCache('/api/v2/dashboard', { total: 1 });
		clearRefCache({ preserveAuthMe: true });
		const resolvers: Array<(value: unknown) => void> = [];
		const fetcher = vi.fn(
			() =>
				new Promise<unknown>((resolve) => {
					resolvers.push(resolve);
				})
		);
		const inflight = fetchWithRefCache('/api/v2/dashboard', fetcher);
		clearRefCache({ preserveAuthMe: true });
		resolvers[0]!({ total: 99 });
		await Promise.resolve();
		expect(fetcher).toHaveBeenCalledTimes(2);
		resolvers[1]!({ total: 2 });
		await expect(inflight).resolves.toEqual({ total: 2 });
		expect(readRefCache('/api/v2/dashboard')).toEqual({ total: 2 });
	});

	it('keeps category dictionaries so offline forms survive a write', async () => {
		const { clearRefCache, readRefCache, writeRefCache } = await import('./ref-cache');
		const cats = [{ id: 'c1', name: 'Еда' }];
		const subs = [{ id: 's1', name: 'Кафе' }];
		writeRefCache('/api/v2/categories?type=expense', cats);
		writeRefCache('/api/v2/categories/c1/subcategories', subs);
		writeRefCache('/api/v2/ui/meta', { expense_categories: cats });
		writeRefCache('/api/v2/shops', [{ id: 'm1' }]);
		writeRefCache('/api/v2/dashboard', { total: 1 });
		clearRefCache({ preserveAuthMe: true });
		expect(readRefCache('/api/v2/categories?type=expense')).toEqual(cats);
		expect(readRefCache('/api/v2/categories/c1/subcategories')).toEqual(subs);
		expect(readRefCache('/api/v2/ui/meta')).toEqual({ expense_categories: cats });
		expect(readRefCache('/api/v2/shops')).toEqual([{ id: 'm1' }]);
		expect(readRefCache('/api/v2/dashboard')).toEqual({ total: 1 });
	});

	it('seedDictionariesFromUIMeta overwrites dictionaries without clearing other keys', async () => {
		const { readRefCache, seedDictionariesFromUIMeta, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/dashboard', { total: 1 });
		writeRefCache('/api/v2/shops', [{ id: 'old' }]);
		seedDictionariesFromUIMeta({
			expense_categories: [{ id: 'c1' }],
			income_categories: [],
			shops: [{ id: 'm1' }],
			tags: [{ id: 't1' }],
			banks: [{ id: 'b1' }],
			transaction_templates: [{ id: 'tpl1' }],
			debtors: [{ id: 'd1' }]
		});
		expect(readRefCache('/api/v2/shops')).toEqual([{ id: 'm1' }]);
		expect(readRefCache('/api/v2/tags')).toEqual([{ id: 't1' }]);
		expect(readRefCache('/api/v2/banks')).toEqual([{ id: 'b1' }]);
		expect(readRefCache('/api/v2/transaction-templates')).toEqual([{ id: 'tpl1' }]);
		expect(readRefCache('/api/v2/debtors')).toEqual([{ id: 'd1' }]);
		expect(readRefCache('/api/v2/categories?type=expense')).toEqual([{ id: 'c1' }]);
		expect(readRefCache('/api/v2/dashboard')).toEqual({ total: 1 });
	});

	it('seeds empty wallet lists from ui/meta after a mutation clear', async () => {
		const { clearRefCache, readRefCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/ui/meta', {
			wallets: [{ id: 'a1', name: 'Наличные', type: 'cash', status: 'active' }],
			banks: [],
			expense_categories: [{ id: 'c1', name: 'Еда' }],
			income_categories: [],
			debtors: [],
			shops: [],
			tags: [],
			active_credits: [],
			closed_credits: []
		});
		writeRefCache('/api/v2/dashboard', { total: 1, wallets: [] });
		clearRefCache({ preserveAuthMe: true });
		expect(readRefCache('/api/v2/dashboard')).toEqual({ total: 1, wallets: [] });
		expect(readRefCache('/api/v2/wallets?status=active')).toMatchObject([
			{ id: 'a1', name: 'Наличные', type: 'cash', status: 'active' }
		]);
	});

	it('full clear still removes dictionaries', async () => {
		const { clearRefCache, readRefCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/categories?type=expense', [{ id: 'c1' }]);
		writeRefCache('/api/v2/auth/me', { id: 'u1' });
		clearRefCache();
		expect(readRefCache('/api/v2/categories?type=expense')).toBeNull();
		expect(readRefCache('/api/v2/auth/me')).toBeNull();
	});
});

describe('readWalletsFromOfflineCache', () => {
	beforeEach(() => {
		resetRefCacheForTests();
		currentServerUrl = 'http://test.local:8765';
	});

	it('returns cached active wallets list', async () => {
		const { readWalletsFromOfflineCache, writeRefCache } = await import('./ref-cache');
		const rows = [
			{
				id: 'a1',
				name: 'Карта',
				type: 'bank' as const,
				bank_id: null,
				initial_balance: 0,
				balance: 100,
				balance_display: '1.00',
				status: 'active' as const,
				is_primary: true,
				created_at: '',
				updated_at: ''
			}
		];
		writeRefCache('/api/v2/wallets?status=active', rows);
		expect(readWalletsFromOfflineCache('active')).toEqual(rows);
	});

	it('falls back to ui/meta when wallets list was cleared on write', async () => {
		const { readWalletsFromOfflineCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/ui/meta', {
			wallets: [{ id: 'a1', name: 'Наличные', type: 'cash', status: 'active' }],
			banks: [],
			expense_categories: [],
			income_categories: [],
			debtors: [],
			shops: [],
			tags: [],
			active_credits: [],
			closed_credits: []
		});
		expect(readWalletsFromOfflineCache('active')).toMatchObject([
			{ id: 'a1', name: 'Наличные', type: 'cash', status: 'active' }
		]);
	});

	it('ignores empty cached wallets list and falls back to ui/meta', async () => {
		const { readWalletsFromOfflineCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/ui/meta', {
			wallets: [{ id: 'a1', name: 'Наличные', type: 'cash', status: 'active' }],
			banks: [],
			expense_categories: [],
			income_categories: [],
			debtors: [],
			shops: [],
			tags: [],
			active_credits: [],
			closed_credits: []
		});
		writeRefCache('/api/v2/wallets?status=active', []);
		expect(readWalletsFromOfflineCache('active')).toMatchObject([{ id: 'a1' }]);
	});

	it('readCategoriesFromOfflineCache ignores empty list cache', async () => {
		const { readCategoriesFromOfflineCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/ui/meta', {
			expense_categories: [{ id: 'c1', name: 'Еда' }],
			income_categories: []
		});
		writeRefCache('/api/v2/categories?type=expense', []);
		expect(readCategoriesFromOfflineCache('expense')).toMatchObject([{ id: 'c1', name: 'Еда' }]);
	});

	it('adds family dashboard wallets missing from the stale wallets list', async () => {
		const { readRefCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/wallets?status=active', [
			{
				id: 'personal',
				name: 'Мой',
				type: 'cash' as const,
				bank_id: null,
				initial_balance: 0,
				balance: 0,
				balance_display: '0.00',
				status: 'active' as const,
				is_primary: true,
				created_at: '',
				updated_at: ''
			}
		]);
		writeRefCache('/api/v2/dashboard?scope=family', {
			total_balance: 0,
			total_forecast: 0,
			wallets: [
				{
					id: 'hh-cash',
					name: 'Наличка',
					type: 'cash',
					scope: 'family',
					balance: 0,
					balance_display: '0.00',
					forecast_balance: 0,
					forecast_display: '0.00',
					has_future_this_month: false,
					is_primary: false
				}
			],
			debts_summary: { i_owe: 0, owed_to_me: 0 }
		});
		const rows = readRefCache<Array<{ id: string; scope?: string }>>(
			'/api/v2/wallets?status=active'
		);
		expect(rows?.map((row) => row.id).sort()).toEqual(['hh-cash', 'personal']);
		expect(rows?.find((row) => row.id === 'hh-cash')?.scope).toBe('family');
	});

	it('merges dashboard balances into ui/meta wallets', async () => {
		const { readWalletsFromOfflineCache, writeRefCache } = await import('./ref-cache');
		writeRefCache('/api/v2/ui/meta', {
			wallets: [{ id: 'a1', name: 'Карта', type: 'bank', status: 'active' }],
			banks: [],
			expense_categories: [],
			income_categories: [],
			debtors: [],
			shops: [],
			tags: [],
			active_credits: [],
			closed_credits: []
		});
		writeRefCache('/api/v2/dashboard', {
			total_balance: 500,
			total_forecast: 500,
			wallets: [
				{
					id: 'a1',
					name: 'Карта',
					type: 'bank',
					balance: 500,
					balance_display: '5.00',
					forecast_balance: 500,
					forecast_display: '5.00',
					has_future_this_month: false,
					is_primary: true
				}
			],
			recent_transactions: [],
			debts_summary: { i_owe: 0 }
		});
		expect(readWalletsFromOfflineCache('active')?.[0]).toMatchObject({
			id: 'a1',
			balance: 500,
			is_primary: true
		});
	});
});

describe('enrichWalletsWithCachedBalances', () => {
	it('overlays dashboard balances onto wallet list rows', async () => {
		const { enrichWalletsWithCachedBalances } = await import('./ref-cache');
		const rows = enrichWalletsWithCachedBalances(
			[
				{
					id: 'a1',
					name: 'Карта',
					type: 'bank',
					bank_id: null,
					initial_balance: 0,
					balance: 0,
					balance_display: '0.00',
					status: 'active',
					is_primary: false,
					created_at: '',
					updated_at: ''
				}
			],
			{
				total_balance: 500,
				total_forecast: 500,
				wallets: [
					{
						id: 'a1',
						name: 'Карта',
						type: 'bank',
						balance: 500,
						balance_display: '5.00',
						forecast_balance: 500,
						forecast_display: '5.00',
						has_future_this_month: false,
						is_primary: true
					}
				],
				recent_transactions: [],
				debts_summary: {
					i_owe: 0,
					owed_to_me: 0,
					overdue_i_owe: 0,
					overdue_owed_to_me: 0,
					active_count: 0
				}
			}
		);
		expect(rows[0]).toMatchObject({ balance: 500, balance_display: '5.00', is_primary: true });
	});

	it('patches preserved wallet list caches when dashboard is written', async () => {
		const { writeRefCache, readRefCache, resetRefCacheForTests } = await import('./ref-cache');
		resetRefCacheForTests();
		writeRefCache('/api/v2/wallets?status=active', [
			{
				id: 'a1',
				name: 'Карта',
				type: 'bank',
				bank_id: null,
				initial_balance: 0,
				balance: 0,
				balance_display: '0.00',
				status: 'active',
				is_primary: false,
				created_at: '',
				updated_at: ''
			}
		]);
		writeRefCache('/api/v2/dashboard', {
			total_balance: 500,
			total_forecast: 500,
			wallets: [
				{
					id: 'a1',
					name: 'Карта',
					type: 'bank',
					balance: 500,
					balance_display: '5.00',
					forecast_balance: 500,
					forecast_display: '5.00',
					has_future_this_month: false,
					is_primary: true
				}
			],
			recent_transactions: [],
			debts_summary: {
				i_owe: 0,
				owed_to_me: 0,
				overdue_i_owe: 0,
				overdue_owed_to_me: 0,
				active_count: 0
			}
		});
		expect(readRefCache('/api/v2/wallets?status=active')?.[0]).toMatchObject({
			balance: 500,
			balance_display: '5.00'
		});
	});
});

describe('isPreservedOfflineRefPath', () => {
	it('matches dictionary paths used by offline forms', async () => {
		const { isPreservedOfflineRefPath } = await import('./ref-cache');
		expect(isPreservedOfflineRefPath('/api/v2/auth/me')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/categories?type=income')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/categories/abc/subcategories')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/transaction-templates')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/dashboard')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/wallets?status=active')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/wallets')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/transactions')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/debtors/abc')).toBe(true);
		expect(isPreservedOfflineRefPath('/api/v2/setup/status')).toBe(false);
		expect(isPreservedOfflineRefPath('/api/v2/sync/transaction-changes')).toBe(false);
	});
});

describe('ref-cache catalog scope', () => {
	beforeEach(() => {
		resetRefCacheForTests();
		currentServerUrl = 'http://test.local:8765';
	});

	afterEach(() => {
		resetRefCacheForTests();
	});

	it('stores scope on catalog rows for offline refsForWallet', () => {
		writeRefCache('/api/v2/categories?type=expense&scope=family', [
			{ id: 'c1', name: 'Food', scope: 'family' }
		]);
		expect(readRefCache('/api/v2/categories?type=expense&scope=family')).toEqual([
			{ id: 'c1', name: 'Food', scope: 'family' }
		]);
	});
});

describe('dashboard snapshot seq', () => {
	beforeEach(() => {
		resetRefCacheForTests();
		currentServerUrl = 'http://test.local:8765';
	});

	afterEach(() => {
		resetRefCacheForTests();
	});

	it('moves the counter when dashboard is written inside suppressed notifications without refCacheUpdate', async () => {
		const dash = { total_balance: 10, wallets: [], debts_summary: { i_owe: 0 } };
		await runWithSuppressedRefCacheNotifications(async () => {
			expect(writeRefCache('/api/v2/dashboard', dash)).toBe(true);
			expect(writeRefCache('/api/v2/dashboard', dash)).toBe(false);
			expect(writeRefCache('/api/v2/wallets', [{ id: 'a1' }])).toBe(true);
		});
		expect(get(dashboardSnapshotSeq)).toBe(1);
		expect(get(refCacheUpdate)).toBeNull();

		setWarmRefCacheActive(true);
		setWarmRefCacheActive(false);
		expect(
			writeRefCache('/api/v2/dashboard', {
				total_balance: 11,
				wallets: [],
				debts_summary: { i_owe: 0 }
			})
		).toBe(true);
		expect(get(dashboardSnapshotSeq)).toBe(2);
		expect(get(refCacheUpdate)).toBeNull();

		resetRefCacheForTests();
		expect(get(dashboardSnapshotSeq)).toBe(0);
	});
});
