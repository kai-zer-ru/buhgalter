import { get } from 'svelte/store';
import { _ } from 'svelte-i18n';
import type { Wallet, Bank, Category, Subcategory, UIMetaWalletRef } from '$lib/api/client';
import { sortWalletsForSelect } from '$lib/wallets';
import { walletOwnership, walletOwnershipLabelKey } from '$lib/wallets/group-by-type';
import { familyMe } from '$lib/family/membership';

export type SelectOptionIcon =
	| { type: 'wallet'; walletType: Wallet['type']; bankIcon?: string | null }
	| { type: 'bank'; iconPath: string }
	| { type: 'category'; icon: string };

export type SelectOption = {
	value: string;
	label: string;
	disabled?: boolean;
	header?: boolean;
	badge?: 'family';
	icon?: SelectOptionIcon;
};

export function walletFromUIMetaRef(
	acc: UIMetaWalletRef,
	banks: readonly Bank[]
): Pick<Wallet, 'id' | 'name' | 'type' | 'bank_id' | 'bank_icon' | 'currency' | 'scope'> {
	return {
		id: acc.id,
		name: acc.name,
		type: acc.type,
		bank_id: acc.bank_id ?? null,
		bank_icon: acc.bank_id ? (banks.find((b) => b.id === acc.bank_id)?.icon_path ?? null) : null,
		currency: acc.currency,
		scope: acc.scope
	};
}

export function walletsFromUIMeta(
	refs: readonly UIMetaWalletRef[],
	banks: readonly Bank[]
): Pick<Wallet, 'id' | 'name' | 'type' | 'bank_id' | 'bank_icon' | 'currency' | 'scope'>[] {
	return refs.map((acc) => walletFromUIMetaRef(acc, banks));
}

export function walletSelectIcon(acc: Pick<Wallet, 'type' | 'bank_icon'>): SelectOptionIcon {
	return { type: 'wallet', walletType: acc.type, bankIcon: acc.bank_icon };
}

export function walletRefSelectIcon(
	acc: Pick<UIMetaWalletRef, 'type' | 'bank_id'>,
	banks: readonly Bank[]
): SelectOptionIcon {
	const bankIcon = acc.bank_id
		? (banks.find((b) => b.id === acc.bank_id)?.icon_path ?? null)
		: null;
	return { type: 'wallet', walletType: acc.type, bankIcon };
}

export function categorySelectIcon(cat: Pick<Category, 'icon'>): SelectOptionIcon {
	return { type: 'category', icon: cat.icon };
}

export function subcategorySelectIcon(sub: Pick<Subcategory, 'icon'>): SelectOptionIcon {
	return { type: 'category', icon: sub.icon };
}

export function walletSelectOption(acc: Wallet, label?: string): SelectOption {
	return {
		value: acc.id,
		label: label ?? acc.name,
		icon: walletSelectIcon(acc),
		...(acc.scope === 'family' ? { badge: 'family' as const } : {})
	};
}

export function walletSelectOptions(
	wallets: readonly Wallet[],
	label?: (acc: Wallet) => string
): SelectOption[] {
	const sorted = sortWalletsForSelect(wallets);
	const hasBoth =
		sorted.some((acc) => walletOwnership(acc) === 'family') &&
		sorted.some((acc) => walletOwnership(acc) === 'personal');
	const t = hasBoth ? get(_) : null;
	const out: SelectOption[] = [];
	let lastOwnership: ReturnType<typeof walletOwnership> | null = null;
	for (const acc of sorted) {
		const ownership = walletOwnership(acc);
		if (hasBoth && t && ownership !== lastOwnership) {
			out.push({
				value: `__header_${ownership}`,
				label: t(walletOwnershipLabelKey(ownership, get(familyMe).family?.kind)),
				header: true,
				disabled: true
			});
			lastOwnership = ownership;
		}
		out.push(walletSelectOption(acc, label?.(acc)));
	}
	return out;
}

export function walletRefSelectOption(
	acc: UIMetaWalletRef,
	banks: readonly Bank[],
	label?: string
): SelectOption {
	return {
		value: acc.id,
		label: label ?? acc.name,
		icon: walletRefSelectIcon(acc, banks),
		...(acc.scope === 'family' ? { badge: 'family' as const } : {})
	};
}

export function categorySelectOption(cat: Category, label?: string): SelectOption {
	return { value: cat.id, label: label ?? cat.name, icon: categorySelectIcon(cat) };
}

export function categorySelectOptions(
	categories: readonly Category[],
	label?: (cat: Category) => string
): SelectOption[] {
	return categories.map((cat) => categorySelectOption(cat, label?.(cat)));
}

export function subcategorySelectOption(sub: Subcategory, label?: string): SelectOption {
	return { value: sub.id, label: label ?? sub.name, icon: subcategorySelectIcon(sub) };
}

export function subcategorySelectOptions(
	subs: readonly Subcategory[],
	label?: (sub: Subcategory) => string
): SelectOption[] {
	return subs.map((sub) => subcategorySelectOption(sub, label?.(sub)));
}

export function bankSelectOption(bank: Bank): SelectOption {
	return {
		value: bank.id,
		label: bank.name,
		icon: { type: 'bank', iconPath: bank.icon_path }
	};
}

export function bankSelectOptions(banks: readonly Bank[]): SelectOption[] {
	return banks.map(bankSelectOption);
}

export function depositBankSelectOptions(banks: readonly Bank[]): SelectOption[] {
	return [
		{
			value: '',
			label: get(_)('wallets.type.cash'),
			icon: { type: 'wallet', walletType: 'cash' }
		},
		...bankSelectOptions(banks)
	];
}
