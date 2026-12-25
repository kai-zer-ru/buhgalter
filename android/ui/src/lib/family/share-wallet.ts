import { familyKindKey, familyMe } from './membership';
import { get } from 'svelte/store';
import { _ } from 'svelte-i18n';
import {
	ApiError,
	shareWallet,
	unshareWallet,
	type Wallet,
	type FamilyMe,
	type ShareWalletResult,
	type ShareLink
} from '$lib/api/client';
import { formatApiError } from '$lib/api/errors';
import { confirm } from '$lib/confirm';
import { requireOnline } from '$lib/offline/require-online';
import { toast } from '$lib/toast';

export function canShareWallet(acc: Wallet, me: FamilyMe | null | undefined): boolean {
	return Boolean(me?.family) && acc.scope !== 'family' && acc.status === 'active';
}

export function canUnshareWallet(acc: Wallet, me: FamilyMe | null | undefined): boolean {
	return acc.scope === 'family' && acc.status === 'active' && me?.role === 'owner';
}

function walletName(id: string, wallets: readonly Wallet[]): string {
	return wallets.find((acc) => acc.id === id)?.name ?? id;
}

export function formatShareLinkedLines(
	acc: Wallet,
	links: ShareLink[],
	wallets: readonly Wallet[],
	t: (key: string, opts?: { values?: Record<string, string> }) => string
): string[] {
	return links.map((link) => {
		const other = walletName(link.id, wallets);
		const values = { from: acc.name, to: other, name: other };
		if (link.kind === 'payment_wallet') {
			return t('wallets.share.linked.payment', { values });
		}
		if (link.kind === 'auto_topup_source') {
			return t('wallets.share.linked.autoTopup', { values });
		}
		if (link.kind === 'credit_payment_wallet') {
			return t('wallets.share.linked.creditPay', { values });
		}
		if (link.kind === 'debt_settle_wallet') {
			return t('wallets.share.linked.debtSettle', { values });
		}
		return t('wallets.share.linked.generic', { values });
	});
}

async function showLinkedPersonal(err: ApiError, acc: Wallet, wallets: readonly Wallet[]) {
	const t = get(_);
	const lines = formatShareLinkedLines(acc, err.details?.links ?? [], wallets, t);
	const message = [t('wallets.share.linked.hint'), ...lines].filter(Boolean).join(' ');
	await confirm({
		title: t('wallets.share.linked.title'),
		message,
		acknowledgeOnly: true
	});
}

function toastMoved(result: ShareWalletResult, okKey: string) {
	const t = get(_);
	const count = result.details?.moved?.transactions;
	if (count != null) {
		toast.success(t('wallets.share.moved', { values: { count: String(count) } }));
		return;
	}
	toast.success(t(okKey));
}

export async function promptShareWallet(
	acc: Wallet,
	wallets: readonly Wallet[]
): Promise<ShareWalletResult | null> {
	if (!requireOnline()) return null;
	const t = get(_);
	const ok = await confirm({
		title: t('wallets.share'),
		message: t(familyKindKey('wallets.share.confirm', get(familyMe).family?.kind), {
			values: { name: acc.name }
		}),
		confirmLabel: t('wallets.share')
	});
	if (!ok) return null;
	try {
		const result = await shareWallet(acc.id);
		const { resetCachesAfterMembershipChange } = await import('./membership-cache');
		resetCachesAfterMembershipChange();
		toastMoved(result, 'wallets.share.ok');
		return result;
	} catch (err) {
		if (err instanceof ApiError && err.code === 'ERR_SHARE_LINKED_PERSONAL') {
			await showLinkedPersonal(err, acc, wallets);
			return null;
		}
		toast.error(formatApiError(err));
		return null;
	}
}

export async function promptUnshareWallet(acc: Wallet): Promise<ShareWalletResult | null> {
	if (!requireOnline()) return null;
	const t = get(_);
	const ownerName = acc.original_owner?.display_name ?? t('family.owner');
	const ok = await confirm({
		title: t('wallets.unshare'),
		message: t('wallets.unshare.confirm', { values: { name: ownerName } }),
		confirmLabel: t('wallets.unshare')
	});
	if (!ok) return null;
	try {
		const result = await unshareWallet(acc.id);
		const { resetCachesAfterMembershipChange } = await import('./membership-cache');
		resetCachesAfterMembershipChange();
		toastMoved(result, 'wallets.unshare.ok');
		return result;
	} catch (err) {
		toast.error(formatApiError(err));
		return null;
	}
}
