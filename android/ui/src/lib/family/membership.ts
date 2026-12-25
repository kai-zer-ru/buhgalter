import { writable } from 'svelte/store';
import { getFamilyMe, type FamilyMe } from '$lib/api/client';
import { isFeatureEnabled } from '$lib/features';
import { writeStoredCatalogScope } from './catalog-scope';
import {
	applyFamilyMembershipSnapshot,
	clearFamilyMembershipFingerprint
} from './membership-cache';

export const familyMe = writable<FamilyMe>({ family: null });

/** True once the server confirmed membership (not the boot placeholder / an offline error). */
export const familyMeLoaded = writable(false);

export async function refreshFamilyMe(): Promise<FamilyMe> {
	if (!isFeatureEnabled('family')) {
		const empty = { family: null };
		applyFamilyMembershipSnapshot(empty);
		familyMe.set(empty);
		familyMeLoaded.set(true);
		return empty;
	}
	try {
		const me = await getFamilyMe();
		applyFamilyMembershipSnapshot(me);
		// Left / kicked: a stored family tab would hide personal wallets with no tabs to switch back.
		if (!me.family) writeStoredCatalogScope('all');
		familyMe.set(me);
		familyMeLoaded.set(true);
		return me;
	} catch (err) {
		applyFamilyMembershipSnapshot({ family: null });
		familyMe.set({ family: null });
		familyMeLoaded.set(false);
		throw err;
	}
}

export function clearFamilyMe() {
	familyMeLoaded.set(false);
	clearFamilyMembershipFingerprint();
	familyMe.set({ family: null });
}

export function inFamily(me: FamilyMe | null | undefined): boolean {
	return Boolean(me?.family);
}

export function familyNavLabelKey(me: FamilyMe | null | undefined): string {
	if (me?.family?.kind === 'team') return 'family.kind.team';
	if (me?.family?.kind === 'family') return 'family.kind.family';
	return 'settings.tab.family';
}

/** i18n key for the current group kind: `<base>.team` for teams, the family wording otherwise. */
export function familyKindKey(base: string, kind: string | null | undefined): string {
	return kind === 'team' ? `${base}.team` : base;
}
