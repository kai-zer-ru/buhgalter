import { describe, expect, it } from 'vitest';
import { matchRefByName, refsForWallet, remapRefIds } from './refs-for-wallet';

describe('refsForWallet', () => {
	it('keeps personal refs for a personal wallet and missing scope', () => {
		const refs = [
			{ id: 'p', name: 'Food', scope: 'personal' as const },
			{ id: 'h', name: 'Food', scope: 'family' as const },
			{ id: 'old', name: 'Legacy' }
		];
		expect(refsForWallet({ scope: 'personal' }, refs).map((r) => r.id)).toEqual(['p', 'old']);
		expect(refsForWallet({}, refs).map((r) => r.id)).toEqual(['p', 'old']);
	});

	it('keeps family refs for a family wallet', () => {
		const refs = [
			{ id: 'p', name: 'Food', scope: 'personal' as const },
			{ id: 'h', name: 'Groceries', scope: 'family' as const }
		];
		expect(refsForWallet({ scope: 'family' }, refs).map((r) => r.id)).toEqual(['h']);
	});
});

describe('matchRefByName', () => {
	it('prefers the same id, then the same name in the new catalog', () => {
		const current = { id: 'old', name: 'Food' };
		expect(matchRefByName(current, [{ id: 'old', name: 'Food' }])?.id).toBe('old');
		expect(matchRefByName(current, [{ id: 'new', name: 'Food' }])?.id).toBe('new');
		expect(matchRefByName(current, [{ id: 'x', name: 'Other' }])).toBeUndefined();
	});
});

describe('remapRefIds', () => {
	it('drops refs that have no name match', () => {
		const { next, dropped } = remapRefIds(
			[
				{ id: 'a', name: 'Alpha' },
				{ id: 'b', name: 'Beta' }
			],
			[{ id: 'a2', name: 'Alpha' }]
		);
		expect(next.map((r) => r.id)).toEqual(['a2']);
		expect(dropped).toBe(true);
	});
});
