import type { Wallet } from '$lib/api/client';
import { groupWalletsForDisplay } from '$lib/wallets/group-by-type';
import { formatMoneyForInput, fromCents } from '$lib/money';

/** Stored initial balance (kopecks) → value for the wallet edit form. */
export function formatWalletInitialBalanceForEdit(initialBalanceKopecks: number): string {
	return formatMoneyForInput(fromCents(initialBalanceKopecks));
}

/** Default active wallet: primary, else first in list. */
export function defaultWalletId(wallets: readonly Wallet[], explicitId = ''): string {
	if (explicitId) return explicitId;
	return wallets.find((a) => a.is_primary)?.id ?? wallets[0]?.id ?? '';
}

/** Cash/bank only — credit cards cannot be the default wallet. */
export function canSetAsPrimary(acc: {
	type: Wallet['type'];
	status?: Wallet['status'];
	is_primary: boolean;
	scope?: string;
}): boolean {
	if (acc.is_primary) return false;
	if (acc.status != null && acc.status !== 'active') return false;
	if (acc.scope === 'family') return false;
	return acc.type !== 'credit_card' && acc.type !== 'deposit';
}

/**
 * Select lists: same order as home /wallets —
 * personal then family; cash → bank (primary first within type), then credit cards, then deposits.
 */
export function sortWalletsForSelect<
	T extends { type: Wallet['type']; is_primary?: boolean; scope?: string }
>(wallets: readonly T[]): T[] {
	return groupWalletsForDisplay(wallets).flatMap((group) => group.wallets);
}
