import { get } from 'svelte/store';
import { _ } from 'svelte-i18n';
import { deleteWallet, type Wallet } from '$lib/api/client';
import { OnlineOnlyError, requireOnline } from '$lib/offline/require-online';
import { archiveWallet } from '$lib/offline/wallets-api';
import { confirmWalletTransfer } from '$lib/wallets/wallet-transfer-confirm';
import {
	defaultTransferWalletId,
	needsBalanceTransfer,
	transferWalletOptions
} from '$lib/transfer-wallets';
import { isCreditCard, isCreditCardFullyPaid } from '$lib/credit-card';

export type PromptWalletInactiveParams = {
	acc: Wallet;
	activeWallets: Wallet[];
};

async function promptCreditCardInactive(
	acc: Wallet,
	action: 'archive' | 'delete'
): Promise<{ ok: boolean; transferToWalletId?: string }> {
	const { confirm } = await import('$lib/confirm');
	if (!isCreditCardFullyPaid(acc)) {
		await confirm({
			message: get(_)('wallets.confirm.creditCardNotFullyPaid'),
			acknowledgeOnly: true
		});
		return { ok: false };
	}
	const ok = await confirm({
		message: get(_)(action === 'archive' ? 'wallets.confirm.archive' : 'wallets.confirm.delete'),
		confirmLabel: get(_)(action === 'archive' ? 'wallets.action.archive' : 'common.delete'),
		danger: action === 'delete'
	});
	return { ok };
}

async function promptWithBalanceTransfer(opts: {
	acc: Wallet;
	activeWallets: Wallet[];
	message: string;
	balanceMessageBeforeKey: string;
	balanceMessageAfterKey: string;
	confirmLabel: string;
	danger: boolean;
}): Promise<{ ok: boolean; transferToWalletId?: string }> {
	const transferOptions = transferWalletOptions(opts.activeWallets, opts.acc.id);
	const result = await confirmWalletTransfer({
		message: opts.message,
		needsTransfer: true,
		balanceMessageBefore: get(_)(opts.balanceMessageBeforeKey),
		balanceMessageAfter: get(_)(opts.balanceMessageAfterKey),
		balanceDisplay: opts.acc.balance_display,
		transferLabel: get(_)('wallets.confirm.transferTo'),
		noTargetsMessage:
			transferOptions.length === 0 ? get(_)('wallets.confirm.inactiveNoTargets') : '',
		transferOptions,
		initialTransferWalletId: defaultTransferWalletId(opts.activeWallets, opts.acc.id),
		confirmLabel: opts.confirmLabel,
		danger: opts.danger
	});
	return result;
}

export async function promptArchiveWallet({
	acc,
	activeWallets
}: PromptWalletInactiveParams): Promise<{ ok: boolean; transferToWalletId?: string }> {
	if (isCreditCard(acc)) {
		return promptCreditCardInactive(acc, 'archive');
	}
	if (!needsBalanceTransfer(acc)) {
		const { confirm } = await import('$lib/confirm');
		const ok = await confirm({
			message: get(_)('wallets.confirm.archive'),
			confirmLabel: get(_)('wallets.action.archive'),
			danger: false
		});
		return { ok };
	}
	return promptWithBalanceTransfer({
		acc,
		activeWallets,
		message: get(_)('wallets.confirm.archive'),
		balanceMessageBeforeKey: 'wallets.confirm.archiveWithBalance.before',
		balanceMessageAfterKey: 'wallets.confirm.archiveWithBalance.after',
		confirmLabel: get(_)('wallets.action.archive'),
		danger: false
	});
}

export async function promptDeleteWallet({
	acc,
	activeWallets
}: PromptWalletInactiveParams): Promise<{ ok: boolean; transferToWalletId?: string }> {
	if (isCreditCard(acc)) {
		return promptCreditCardInactive(acc, 'delete');
	}
	if (!needsBalanceTransfer(acc)) {
		const { confirm } = await import('$lib/confirm');
		const ok = await confirm({
			message: get(_)('wallets.confirm.delete'),
			confirmLabel: get(_)('common.delete'),
			danger: true
		});
		return { ok };
	}
	return promptWithBalanceTransfer({
		acc,
		activeWallets,
		message: get(_)('wallets.confirm.delete'),
		balanceMessageBeforeKey: 'wallets.confirm.deleteWithBalance.before',
		balanceMessageAfterKey: 'wallets.confirm.deleteWithBalance.after',
		confirmLabel: get(_)('common.delete'),
		danger: true
	});
}

export async function executeArchiveWallet(
	acc: Wallet,
	transferToWalletId?: string
): Promise<Wallet> {
	return archiveWallet(acc.id, transferToWalletId);
}

export async function executeDeleteWallet(
	acc: Wallet,
	transferToWalletId?: string
): Promise<void> {
	if (!requireOnline('offline.onlineOnly.walletDelete')) {
		throw new OnlineOnlyError('offline.onlineOnly.walletDelete');
	}
	await deleteWallet(acc.id, transferToWalletId);
}
