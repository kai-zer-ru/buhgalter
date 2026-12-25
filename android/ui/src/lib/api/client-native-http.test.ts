import { beforeEach, describe, expect, it, vi } from 'vitest';

const nativeHttpRequest = vi.fn();

vi.mock('svelte-i18n', () => ({
	locale: { subscribe: () => () => {} }
}));

vi.mock('$lib/platform/native', () => ({
	isNativeApp: () => true
}));

vi.mock('$lib/platform/server-url', () => ({
	getApiBase: () => 'https://buh.example.com'
}));

vi.mock('$lib/platform/ssl-trust', () => ({
	isHttpsOrigin: () => true,
	isOriginTrusted: () => true,
	nativeHttpRequest: (...args: unknown[]) => nativeHttpRequest(...args),
	nativeResultToApiError: () => null
}));

vi.mock('$lib/offline/network', () => ({
	shouldUseOfflineQueue: () => false
}));

vi.mock('$lib/offline/server-connectivity', () => ({
	isServerOfflineMode: () => false
}));

vi.mock('$lib/api/cache', () => ({
	cachedGet: vi.fn(),
	invalidateApiCache: vi.fn(),
	seedStaticRef: vi.fn()
}));

vi.mock('$lib/offline/ref-cache', () => ({
	clearRefCache: vi.fn(),
	fetchWithRefCache: vi.fn(),
	isOfflineFetchError: () => false,
	OfflineCacheMissError: class OfflineCacheMissError extends Error {},
	readCategoriesFromUIMetaCache: vi.fn(),
	seedCategoriesFromUIMeta: vi.fn(),
	seedDictionariesFromUIMeta: vi.fn(),
	shouldInvalidateRefCacheOnWrite: () => true,
	shouldPersistRefCache: () => false
}));

vi.mock('$lib/offline/transaction-index', () => ({
	indexTransactions: vi.fn()
}));

vi.mock('$lib/auth/session-expired', () => ({
	notifySessionExpired: vi.fn(),
	shouldLogoutOnApi401: () => false
}));

vi.mock('$lib/platform/auth-token', () => ({
	authHeaders: () => ({ Authorization: 'Bearer test' }),
	getAuthToken: () => 'test'
}));

vi.mock('$lib/platform/debug-log', () => ({
	logApiRequest: () => 0,
	logApiResponse: vi.fn()
}));

vi.mock('$lib/platform/abort-timeout', () => ({
	abortTimeout: () => undefined
}));

vi.mock('$lib/receipt/compress-photo', () => ({
	compressReceiptPhoto: (file: File) => Promise.resolve(file)
}));

describe('native HTTPS API client', () => {
	beforeEach(() => {
		vi.clearAllMocks();
	});

	it('treats DELETE 204 with empty body as success', async () => {
		nativeHttpRequest.mockResolvedValue({
			status: 204,
			ok: true,
			body: ''
		});

		const { deleteTransfer } = await import('./client');
		await expect(deleteTransfer('group-1')).resolves.toBeUndefined();
		expect(nativeHttpRequest).toHaveBeenCalledWith(
			'https://buh.example.com/api/v2/transfers/group-1',
			expect.objectContaining({ method: 'DELETE' })
		);
	});

	it('treats DELETE transaction 204 with empty body as success', async () => {
		nativeHttpRequest.mockResolvedValue({
			status: 204,
			ok: true,
			body: undefined
		});

		const { deleteTransaction } = await import('./client');
		await expect(deleteTransaction('tx-1')).resolves.toBeUndefined();
	});

	it('waits longer for multipart bodies than for JSON', async () => {
		const { apiAbortTimeoutMs } = await import('./client');
		expect(apiAbortTimeoutMs(new FormData())).toBe(180_000);
		expect(apiAbortTimeoutMs(JSON.stringify({ a: 1 }))).toBe(12_000);
		expect(apiAbortTimeoutMs(undefined)).toBe(12_000);
		expect(apiAbortTimeoutMs(undefined, '/api/v2/admin/backups/run')).toBe(180_000);
		expect(apiAbortTimeoutMs(undefined, '/api/v2/wallets')).toBe(12_000);
	});

	it('sends receipt scan upload as native multipart on HTTPS', async () => {
		nativeHttpRequest.mockResolvedValue({
			status: 201,
			ok: true,
			body: JSON.stringify({ id: 'job-1', status: 'queued' })
		});

		const file = new File([new Uint8Array([9, 8, 7])], 'chek.jpg', { type: 'image/jpeg' });
		const { createReceiptScanJob } = await import('./client');
		await createReceiptScanJob(file);

		expect(nativeHttpRequest).toHaveBeenCalledWith(
			'https://buh.example.com/api/v2/receipts/scan-jobs',
			expect.objectContaining({
				method: 'POST',
				body: undefined,
				multipart: [
					{
						name: 'image',
						filename: 'chek.jpg',
						mime: 'image/jpeg',
						base64: 'CQgH'
					}
				]
			})
		);
	});
});
