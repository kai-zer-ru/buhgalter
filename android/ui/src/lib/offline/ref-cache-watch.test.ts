import { describe, expect, it } from 'vitest';
import { refCachePathMatches } from './ref-cache-watch';

describe('refCachePathMatches', () => {
	it('matches exact path with query', () => {
		const path = '/api/v2/transactions?kind=manual&page=1';
		expect(refCachePathMatches(path, path)).toBe(true);
	});

	it('matches same base path', () => {
		expect(
			refCachePathMatches('/api/v2/transactions?kind=future', '/api/v2/transactions?kind=manual')
		).toBe(true);
	});

	it('does not match unrelated path', () => {
		expect(refCachePathMatches('/api/v2/wallets', '/api/v2/dashboard')).toBe(false);
	});

	it('matches any path in array', () => {
		expect(refCachePathMatches('/api/v2/banks', ['/api/v2/dashboard', '/api/v2/banks'])).toBe(true);
	});
});
