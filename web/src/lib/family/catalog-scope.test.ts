import { describe, expect, it } from 'vitest';
import { catalogScopeQuery, dashboardRefPath } from './catalog-scope';

describe('dashboardRefPath', () => {
	it('keeps the unscoped dashboard URL for all', () => {
		expect(dashboardRefPath('all')).toBe('/api/v2/dashboard');
		expect(dashboardRefPath()).toBe('/api/v2/dashboard');
		expect(catalogScopeQuery('all')).toBe('');
	});

	it('uses a distinct cache key per catalog tab', () => {
		expect(dashboardRefPath('personal')).toBe('/api/v2/dashboard?scope=personal');
		expect(dashboardRefPath('family')).toBe('/api/v2/dashboard?scope=family');
		expect(dashboardRefPath('personal')).not.toBe(dashboardRefPath('family'));
		expect(dashboardRefPath('personal')).not.toBe(dashboardRefPath('all'));
	});
});
