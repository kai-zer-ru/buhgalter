import { describe, expect, it } from 'vitest';
import { familyKindKey, familyNavLabelKey } from './membership';

describe('familyNavLabelKey', () => {
	it('falls back to the combined menu title without a group', () => {
		expect(familyNavLabelKey({ family: null })).toBe('settings.tab.family');
		expect(familyNavLabelKey(null)).toBe('settings.tab.family');
	});

	it('uses family or team once the group exists', () => {
		expect(
			familyNavLabelKey({
				family: { id: 'h', name: 'A', kind: 'family', created_at: '' }
			})
		).toBe('family.kind.family');
		expect(
			familyNavLabelKey({
				family: { id: 'h', name: 'B', kind: 'team', created_at: '' }
			})
		).toBe('family.kind.team');
	});
});

describe('familyKindKey', () => {
	it('uses the team variant only for teams', () => {
		expect(familyKindKey('wallets.shared.toggle', 'team')).toBe('wallets.shared.toggle.team');
		expect(familyKindKey('wallets.shared.toggle', 'family')).toBe('wallets.shared.toggle');
		expect(familyKindKey('family.leave', undefined)).toBe('family.leave');
	});
});
