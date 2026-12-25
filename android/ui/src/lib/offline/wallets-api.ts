import {
	createWallet as apiCreateWallet,
	updateWallet as apiUpdateWallet,
	archiveWallet as apiArchiveWallet,
	unarchiveWallet as apiUnarchiveWallet,
	ApiError,
	isTransientHttpError,
	type Wallet
} from '$lib/api/client';
import {
	isConnectionError,
	markServerOffline,
	shouldTryServer
} from '$lib/offline/server-connectivity';
import { shouldUseOfflineQueue } from '$lib/offline/network';
import {
	onWalletArchived,
	onWalletCreated,
	onWalletUnarchived,
	onWalletUpdated
} from '$lib/offline/ref-cache-mutations';
import { refreshMergeMeta } from '$lib/offline/merge';
import {
	enqueueWalletArchive,
	enqueueWalletCreate,
	enqueueWalletUnarchive,
	enqueueWalletUpdate,
	makeLocalKey
} from '$lib/offline/store';
import type { WalletCreatePayload, WalletUpdatePayload } from '$lib/offline/types';
import { isLocalEntityKey } from '$lib/offline/types';
import { afterOnlineWrite } from '$lib/offline/after-online-write';

function isOfflineError(err: unknown): boolean {
	return isConnectionError(err) || (err instanceof ApiError && isTransientHttpError(err.status));
}

async function tryOnline<T>(fn: () => Promise<T>): Promise<T | null> {
	try {
		return await fn();
	} catch (err) {
		if (isOfflineError(err)) {
			markServerOffline();
			return null;
		}
		throw err;
	}
}

function localWallet(id: string, payload: WalletCreatePayload): Wallet {
	const ts = new Date().toISOString();
	const initial = Number.parseFloat(payload.initial_balance) || 0;
	return {
		id,
		name: payload.name,
		type: payload.type,
		bank_id: payload.bank_id ?? null,
		initial_balance: initial,
		balance: initial,
		balance_display: payload.initial_balance,
		credit_limit: payload.credit_limit ? Number.parseFloat(payload.credit_limit) : null,
		payment_wallet_id: payload.payment_wallet_id ?? null,
		currency: payload.currency,
		scope: payload.shared ? 'family' : 'personal',
		status: 'active',
		is_primary: false,
		created_at: ts,
		updated_at: ts
	};
}

export async function createWallet(payload: WalletCreatePayload): Promise<Wallet> {
	if (payload.shared || !shouldUseOfflineQueue()) {
		const wallet = await apiCreateWallet(payload);
		onWalletCreated(wallet);
		void refreshMergeMeta();
		return wallet;
	}
	if (await shouldTryServer()) {
		const res = await tryOnline(() => apiCreateWallet(payload));
		if (res) {
			onWalletCreated(res);
			void refreshMergeMeta();
			afterOnlineWrite();
			return res;
		}
	}
	const localKey = makeLocalKey();
	enqueueWalletCreate(localKey, payload);
	const wallet = localWallet(localKey, payload);
	onWalletCreated(wallet);
	void refreshMergeMeta();
	return wallet;
}

export async function updateWallet(id: string, payload: WalletUpdatePayload): Promise<Wallet> {
	if (!shouldUseOfflineQueue()) {
		const wallet = await apiUpdateWallet(id, payload);
		onWalletUpdated(wallet);
		void refreshMergeMeta();
		return wallet;
	}
	if (await shouldTryServer()) {
		const res = await tryOnline(() => apiUpdateWallet(id, payload));
		if (res) {
			onWalletUpdated(res);
			void refreshMergeMeta();
			afterOnlineWrite();
			return res;
		}
	}
	enqueueWalletUpdate(id, payload);
	const wallet: Wallet = {
		id,
		name: payload.name,
		type: 'cash',
		bank_id: payload.bank_id ?? null,
		initial_balance: payload.initial_balance ? Number.parseFloat(payload.initial_balance) : 0,
		balance: payload.initial_balance ? Number.parseFloat(payload.initial_balance) : 0,
		balance_display: payload.initial_balance ?? '0',
		credit_limit: payload.credit_limit ? Number.parseFloat(payload.credit_limit) : null,
		payment_wallet_id: payload.payment_wallet_id ?? null,
		auto_topup_enabled: payload.auto_topup_enabled,
		status: 'active',
		is_primary: false,
		created_at: new Date().toISOString(),
		updated_at: new Date().toISOString()
	};
	onWalletUpdated(wallet);
	void refreshMergeMeta();
	return wallet;
}

export async function archiveWallet(id: string, transferToWalletId?: string): Promise<Wallet> {
	if (!shouldUseOfflineQueue()) {
		const wallet = await apiArchiveWallet(id, transferToWalletId);
		onWalletArchived(wallet);
		void refreshMergeMeta();
		return wallet;
	}
	if (isLocalEntityKey(id)) {
		enqueueWalletArchive(id, transferToWalletId);
		const stub = localWallet(id, {
			name: '',
			type: 'cash',
			initial_balance: '0'
		});
		onWalletArchived({ ...stub, status: 'archived' });
		void refreshMergeMeta();
		return { ...stub, status: 'archived' };
	}
	if (await shouldTryServer()) {
		const res = await tryOnline(() => apiArchiveWallet(id, transferToWalletId));
		if (res) {
			onWalletArchived(res);
			void refreshMergeMeta();
			afterOnlineWrite();
			return res;
		}
	}
	enqueueWalletArchive(id, transferToWalletId);
	const stub: Wallet = {
		id,
		name: '',
		type: 'cash',
		bank_id: null,
		initial_balance: 0,
		balance: 0,
		balance_display: '0',
		status: 'archived',
		is_primary: false,
		created_at: new Date().toISOString(),
		updated_at: new Date().toISOString()
	};
	onWalletArchived(stub);
	void refreshMergeMeta();
	return stub;
}

export async function unarchiveWallet(id: string): Promise<Wallet> {
	if (!shouldUseOfflineQueue()) {
		const wallet = await apiUnarchiveWallet(id);
		onWalletUnarchived(wallet);
		void refreshMergeMeta();
		return wallet;
	}
	if (await shouldTryServer()) {
		const res = await tryOnline(() => apiUnarchiveWallet(id));
		if (res) {
			onWalletUnarchived(res);
			void refreshMergeMeta();
			afterOnlineWrite();
			return res;
		}
	}
	enqueueWalletUnarchive(id);
	const stub: Wallet = {
		id,
		name: '',
		type: 'cash',
		bank_id: null,
		initial_balance: 0,
		balance: 0,
		balance_display: '0',
		status: 'active',
		is_primary: false,
		created_at: new Date().toISOString(),
		updated_at: new Date().toISOString()
	};
	onWalletUnarchived(stub);
	void refreshMergeMeta();
	return stub;
}
