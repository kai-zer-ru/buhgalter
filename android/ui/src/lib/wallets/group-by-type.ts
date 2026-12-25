import type { WalletType } from '$lib/api/client';

type WithWalletType = { type: WalletType; is_primary?: boolean; scope?: string };

export type WalletGroupKind = 'my_funds' | 'credit_funds' | 'deposit';
export type WalletOwnership = 'personal' | 'family';

export type WalletDisplayGroup<T> = {
	ownership: WalletOwnership;
	kind: WalletGroupKind;
	wallets: T[];
};

export function walletOwnership<T extends { scope?: string }>(acc: T): WalletOwnership {
	return acc.scope === 'family' ? 'family' : 'personal';
}

export function walletOwnershipLabelKey(ownership: WalletOwnership, groupKind?: string): string {
	if (ownership === 'family') {
		return groupKind === 'team' ? 'family.kind.team' : 'family.kind.family';
	}
	return 'family.wallets.personal';
}

export function walletGroupKind(group: readonly WithWalletType[]): WalletGroupKind {
	if (group.some((a) => a.type === 'deposit')) return 'deposit';
	return group.some((a) => a.type === 'credit_card') ? 'credit_funds' : 'my_funds';
}

export function walletGroupLabelKey(kind: WalletGroupKind): string {
	if (kind === 'credit_funds') return 'wallets.group.creditFunds';
	if (kind === 'deposit') return 'wallets.group.deposit';
	return 'wallets.group.myFunds';
}

/**
 * «Мои средства»: cash before bank; within each type primary first.
 * «Кредитные средства»: credit cards (unchanged order).
 */
export function groupWalletsByType<T extends WithWalletType>(wallets: readonly T[]): T[][] {
	const cashAndBank: T[] = [];
	const creditCards: T[] = [];
	const deposits: T[] = [];
	for (const acc of wallets) {
		if (acc.type === 'credit_card') {
			creditCards.push(acc);
		} else if (acc.type === 'deposit') {
			deposits.push(acc);
		} else {
			cashAndBank.push(acc);
		}
	}
	cashAndBank.sort((a, b) => {
		if (a.type !== b.type) {
			return a.type === 'cash' ? -1 : 1;
		}
		const ap = a.is_primary ? 1 : 0;
		const bp = b.is_primary ? 1 : 0;
		return bp - ap;
	});
	const groups: T[][] = [];
	if (cashAndBank.length > 0) groups.push(cashAndBank);
	if (creditCards.length > 0) groups.push(creditCards);
	if (deposits.length > 0) groups.push(deposits);
	return groups;
}

/** Personal cash/bank, then credit, then deposits; the same groups for family wallets. */
export function groupWalletsForDisplay<T extends WithWalletType>(
	wallets: readonly T[]
): WalletDisplayGroup<T>[] {
	const personal = wallets.filter((acc) => walletOwnership(acc) === 'personal');
	const family = wallets.filter((acc) => walletOwnership(acc) === 'family');
	const out: WalletDisplayGroup<T>[] = [];
	for (const group of groupWalletsByType(personal)) {
		out.push({ ownership: 'personal', kind: walletGroupKind(group), wallets: group });
	}
	for (const group of groupWalletsByType(family)) {
		out.push({ ownership: 'family', kind: walletGroupKind(group), wallets: group });
	}
	return out;
}

export type WalletOwnershipSection<T> = {
	ownership: WalletOwnership;
	groups: WalletDisplayGroup<T>[];
};

/** One heading per ownership (personal / family), with fund groups nested. */
export function groupWalletsByOwnership<T>(
	groups: readonly WalletDisplayGroup<T>[]
): WalletOwnershipSection<T>[] {
	const byOwnership = new Map<WalletOwnership, WalletDisplayGroup<T>[]>();
	for (const group of groups) {
		const list = byOwnership.get(group.ownership) ?? [];
		list.push(group);
		byOwnership.set(group.ownership, list);
	}
	const sections: WalletOwnershipSection<T>[] = [];
	for (const ownership of ['personal', 'family'] as const) {
		const list = byOwnership.get(ownership);
		if (list?.length) sections.push({ ownership, groups: list });
	}
	return sections;
}
