import type { Wallet } from '$lib/api/client';
import { walletSelectOptions, type SelectOption } from '$lib/select-options';

export type WalletSelectOption = SelectOption;

/** Wallet options for transfer selects; excludes the wallet chosen in the opposite field. */
export function transferWalletOptions(
	wallets: readonly Wallet[],
	excludeId: string
): WalletSelectOption[] {
	return walletSelectOptions(wallets.filter((acc) => acc.id !== excludeId));
}

/** Cash/bank with positive balance must transfer funds before archive or delete. */
export function needsBalanceTransfer(acc: Wallet): boolean {
	return acc.type !== 'credit_card' && acc.balance > 0;
}

/** Default target for balance transfer: primary wallet, else first in the list. */
export function defaultTransferWalletId(wallets: readonly Wallet[], excludeId: string): string {
	const options = transferWalletOptions(wallets, excludeId);
	const first = options.find((option) => !option.header && !option.disabled);
	if (!first) return '';
	const primary = wallets.find((acc) => acc.is_primary && acc.id !== excludeId);
	if (primary) return primary.id;
	return first.value;
}

/** @deprecated Use defaultTransferWalletId */
export function pickOtherWalletId(wallets: readonly Wallet[], excludeId: string): string {
	return defaultTransferWalletId(wallets, excludeId);
}
