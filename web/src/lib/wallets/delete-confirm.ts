export {
	walletTransferConfirmStore as walletDeleteConfirmStore,
	confirmWalletTransfer as confirmWalletDelete,
	resolveWalletTransferConfirm as resolveWalletDeleteConfirm,
	setWalletTransferTarget as setWalletDeleteTransferTarget,
	type WalletTransferConfirmOptions as WalletDeleteConfirmOptions,
	type WalletTransferConfirmState as WalletDeleteConfirmState,
	type WalletTransferConfirmResult as WalletDeleteConfirmResult
} from '$lib/wallets/wallet-transfer-confirm';

export { needsBalanceTransfer as needsDeleteTransfer } from '$lib/transfer-wallets';
