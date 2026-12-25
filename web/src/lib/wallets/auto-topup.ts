import type { Wallet } from '$lib/api/client';
import { walletSelectOption } from '$lib/select-options';

type AutoTopupStatusWallet = Pick<Wallet, 'auto_topup_enabled' | 'auto_topup_source_wallet_id'>;
type WalletNameLookup = Pick<Wallet, 'id' | 'name'>;

export function resolveAutoTopupSourceName(
	acc: AutoTopupStatusWallet,
	wallets: WalletNameLookup[]
): string | null {
	if (!acc.auto_topup_enabled || !acc.auto_topup_source_wallet_id) {
		return null;
	}
	return wallets.find((a) => a.id === acc.auto_topup_source_wallet_id)?.name ?? null;
}

export function isAutoTopupEligible(acc: Pick<Wallet, 'type' | 'status'>): boolean {
	return acc.type === 'bank' && acc.status === 'active';
}

export function autoTopupSourceOptions(
	wallets: Wallet[],
	beneficiaryId: string,
	currency?: string
) {
	return wallets
		.filter((a) => a.status === 'active' && a.type === 'bank' && a.id !== beneficiaryId)
		.filter((a) => !currency || a.currency === currency)
		.map((a) => walletSelectOption(a));
}

export function defaultAutoTopupSourceId(
	wallets: Wallet[],
	beneficiaryId: string,
	currency?: string
): string {
	const banks = wallets.filter(
		(a) =>
			a.status === 'active' &&
			a.type === 'bank' &&
			a.id !== beneficiaryId &&
			(!currency || a.currency === currency)
	);
	const primary = banks.find((a) => a.is_primary);
	return primary?.id ?? banks[0]?.id ?? '';
}

export function validateAutoTopupForm(
	enabled: boolean,
	threshold: string,
	target: string,
	sourceId: string
): string | null {
	if (!enabled) return null;
	if (!threshold.trim() || !target.trim() || !sourceId) {
		return 'required';
	}
	const thresholdNum = Number(threshold.replace(/\s/g, '').replace(',', '.'));
	const targetNum = Number(target.replace(/\s/g, '').replace(',', '.'));
	if (!Number.isFinite(thresholdNum) || !Number.isFinite(targetNum)) {
		return 'invalid';
	}
	if (thresholdNum < 0 || targetNum <= 0 || thresholdNum >= targetNum) {
		return 'range';
	}
	return null;
}
