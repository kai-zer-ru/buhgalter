import { get, writable } from 'svelte/store';

export type WalletTransferConfirmOptions = {
	message: string;
	needsTransfer: boolean;
	balanceMessageBefore: string;
	balanceMessageAfter: string;
	balanceDisplay: string;
	transferLabel: string;
	noTargetsMessage: string;
	transferOptions: { value: string; label: string }[];
	initialTransferWalletId?: string;
	confirmLabel?: string;
	cancelLabel?: string;
	danger?: boolean;
};

export type WalletTransferConfirmState = {
	open: boolean;
	options: WalletTransferConfirmOptions;
	transferToWalletId: string;
};

export type WalletTransferConfirmResult = {
	ok: boolean;
	transferToWalletId?: string;
};

const closed: WalletTransferConfirmState = {
	open: false,
	options: {
		message: '',
		needsTransfer: false,
		balanceMessageBefore: '',
		balanceMessageAfter: '',
		balanceDisplay: '',
		transferLabel: '',
		noTargetsMessage: '',
		transferOptions: []
	},
	transferToWalletId: ''
};

export const walletTransferConfirmStore = writable<WalletTransferConfirmState>(closed);

/** @deprecated Use walletTransferConfirmStore */
export const walletDeleteConfirmStore = walletTransferConfirmStore;

let pendingResolve: ((value: WalletTransferConfirmResult) => void) | null = null;

export function confirmWalletTransfer(
	options: WalletTransferConfirmOptions
): Promise<WalletTransferConfirmResult> {
	const initialTransfer =
		options.initialTransferWalletId ?? options.transferOptions[0]?.value ?? '';
	return new Promise((resolve) => {
		if (pendingResolve) {
			pendingResolve({ ok: false });
		}
		pendingResolve = resolve;
		walletTransferConfirmStore.set({
			open: true,
			options,
			transferToWalletId: initialTransfer
		});
	});
}

/** @deprecated Use confirmWalletTransfer */
export const confirmWalletDelete = confirmWalletTransfer;

export function resolveWalletTransferConfirm(
	ok: boolean,
	transferToWalletId?: string
): WalletTransferConfirmResult {
	const current = get(walletTransferConfirmStore);
	const target = ok ? (transferToWalletId ?? current.transferToWalletId).trim() : '';
	const result: WalletTransferConfirmResult = ok
		? { ok: true, transferToWalletId: target || undefined }
		: { ok: false };
	walletTransferConfirmStore.set(closed);
	pendingResolve?.(result);
	pendingResolve = null;
	return result;
}

/** @deprecated Use resolveWalletTransferConfirm */
export const resolveWalletDeleteConfirm = resolveWalletTransferConfirm;

export function setWalletTransferTarget(transferToWalletId: string) {
	walletTransferConfirmStore.update((state) => ({ ...state, transferToWalletId }));
}

/** @deprecated Use setWalletTransferTarget */
export const setWalletDeleteTransferTarget = setWalletTransferTarget;
