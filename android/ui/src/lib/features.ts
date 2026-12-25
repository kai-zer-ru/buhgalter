import { get, writable } from 'svelte/store';
import { getFeatures, type FeaturesSnapshot } from '$lib/api/client';

export const featureFlags = writable<FeaturesSnapshot | null>(null);

const PATH_FEATURE_GATES: Array<{ prefix: string; feature: string }> = [
	{ prefix: '/budget', feature: 'budget' },
	{ prefix: '/stats', feature: 'stats' },
	{ prefix: '/debts', feature: 'debts' },
	{ prefix: '/debtors', feature: 'debts' },
	{ prefix: '/credits', feature: 'credits' },
	{ prefix: '/shops', feature: 'shops_tags' },
	{ prefix: '/tags', feature: 'shops_tags' },
	{ prefix: '/recurring-operations', feature: 'recurring' },
	{ prefix: '/subscriptions', feature: 'subscriptions' },
	{ prefix: '/settings/notifications', feature: 'notifications' },
	{ prefix: '/settings/family', feature: 'family' },
	{ prefix: '/invite', feature: 'family' },
	{ prefix: '/settings/import', feature: 'import_export' },
	{ prefix: '/transaction-templates', feature: 'transaction_templates' },
	{ prefix: '/receipts', feature: 'receipt_scanner' }
];

/** Pass `$featureFlags` from Svelte templates/derived so the UI re-runs when flags load or change. */
export function isFeatureEnabled(
	key: string,
	snap: FeaturesSnapshot | null = get(featureFlags)
): boolean {
	if (!snap) return true;
	if (!(key in snap)) return true;
	return snap[key] === true;
}

export async function loadFeatures(): Promise<void> {
	try {
		const snap = await getFeatures();
		featureFlags.set(snap);
	} catch {
		// Keep previous snapshot offline; only clear when never loaded.
		if (get(featureFlags) === null) {
			featureFlags.set(null);
		}
	}
}

export function clearFeatures() {
	featureFlags.set(null);
}

export function featureRequiredForPath(pathname: string): string | null {
	if (/^\/wallets\/[^/]+\/auto-topup(?:\/|$)/.test(pathname)) {
		return 'balance_maintenance';
	}
	for (const gate of PATH_FEATURE_GATES) {
		if (pathname === gate.prefix || pathname.startsWith(gate.prefix + '/')) {
			return gate.feature;
		}
	}
	return null;
}
