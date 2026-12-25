import { describe, expect, it } from 'vitest';
import { refCachePathMatches, refCacheUpdateMatches } from './ref-cache-watch';

describe('refCachePathMatches', () => {
	it('matches exact path', () => {
		const path = '/api/v2/dashboard';
		expect(refCachePathMatches(path, path)).toBe(true);
	});

	it('does not match unrelated path', () => {
		expect(refCachePathMatches('/api/v2/wallets', '/api/v2/dashboard')).toBe(false);
	});

	it('matches wildcard realtime invalidate', () => {
		expect(refCachePathMatches('*', '/api/v2/dashboard')).toBe(true);
		expect(refCachePathMatches('*', ['/api/v2/wallets', '/api/v2/budget'])).toBe(true);
	});

	it('matches wallet list hint to wallet detail watch', () => {
		expect(refCachePathMatches('/api/v2/wallets', '/api/v2/wallets/acc-1')).toBe(true);
	});

	it('matches wallet detail hint to wallets list watch', () => {
		expect(refCachePathMatches('/api/v2/wallets/acc-1', '/api/v2/wallets')).toBe(true);
	});

	it('matches path ignoring query', () => {
		expect(
			refCachePathMatches('/api/v2/transactions', '/api/v2/transactions?kind=manual&page=1')
		).toBe(true);
	});
});

describe('refCacheUpdateMatches', () => {
	it('matches any of multiple hint paths', () => {
		const update = {
			path: '/api/v2/transactions',
			paths: ['/api/v2/transactions', '/api/v2/dashboard', '/api/v2/wallets']
		};
		expect(refCacheUpdateMatches(update, '/api/v2/dashboard')).toBe(true);
		expect(refCacheUpdateMatches(update, '/api/v2/transaction-templates')).toBe(false);
	});

	it('falls back to single path when paths omitted', () => {
		expect(refCacheUpdateMatches({ path: '/api/v2/budgets' }, '/api/v2/budgets/summary')).toBe(
			true
		);
	});
});
