import { get } from 'svelte/store';
import { beforeEach, describe, expect, it, vi } from 'vitest';

const getFamilyMe = vi.fn();
const isFeatureEnabled = vi.fn(() => true);

vi.mock('$lib/api/client', () => ({
	getFamilyMe: () => getFamilyMe()
}));

vi.mock('$lib/features', () => ({
	isFeatureEnabled: (key: string) => isFeatureEnabled(key)
}));

vi.mock('./membership-cache', () => ({
	applyFamilyMembershipSnapshot: vi.fn(),
	clearFamilyMembershipFingerprint: vi.fn()
}));

const store = new Map<string, string>();
vi.stubGlobal('localStorage', {
	getItem: (k: string) => store.get(k) ?? null,
	setItem: (k: string, v: string) => void store.set(k, v),
	removeItem: (k: string) => void store.delete(k)
});

const { familyMeLoaded, refreshFamilyMe } = await import('./membership');
const { readStoredCatalogScope, writeStoredCatalogScope } = await import('./catalog-scope');

describe('refreshFamilyMe catalog scope fallback', () => {
	beforeEach(() => {
		store.clear();
		getFamilyMe.mockReset();
		isFeatureEnabled.mockReset();
		isFeatureEnabled.mockReturnValue(true);
		familyMeLoaded.set(false);
	});

	it('kicked / left: resets a stored family tab to all', async () => {
		writeStoredCatalogScope('family');
		getFamilyMe.mockResolvedValue({ family: null });
		await refreshFamilyMe();
		expect(readStoredCatalogScope()).toBe('all');
		expect(get(familyMeLoaded)).toBe(true);
	});

	it('still a member: keeps the stored tab', async () => {
		writeStoredCatalogScope('family');
		getFamilyMe.mockResolvedValue({
			family: { id: 'h', name: 'A', kind: 'family', created_at: '' }
		});
		await refreshFamilyMe();
		expect(readStoredCatalogScope()).toBe('family');
	});

	it('network error: keeps the tab and is not a confirmed membership', async () => {
		writeStoredCatalogScope('family');
		familyMeLoaded.set(true);
		getFamilyMe.mockRejectedValue(new Error('offline'));
		await expect(refreshFamilyMe()).rejects.toThrow('offline');
		expect(readStoredCatalogScope()).toBe('family');
		expect(get(familyMeLoaded)).toBe(false);
	});

	it('family module off: does not call GET /family/me', async () => {
		isFeatureEnabled.mockReturnValue(false);
		await refreshFamilyMe();
		expect(getFamilyMe).not.toHaveBeenCalled();
		expect(get(familyMeLoaded)).toBe(true);
	});
});
