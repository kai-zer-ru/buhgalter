import { describe, expect, it } from 'vitest';
import type { Wallet, Bank, Category, Subcategory } from '$lib/api/client';
import {
	walletFromUIMetaRef,
	walletRefSelectIcon,
	walletRefSelectOption,
	walletSelectIcon,
	walletSelectOption,
	bankSelectOption,
	bankSelectOptions,
	depositBankSelectOptions,
	categorySelectIcon,
	subcategorySelectIcon
} from './select-options';

const bank: Bank = {
	id: 'bank-1',
	name: 'Yandex',
	bic: null,
	icon_path: '/icons/yandex.png',
	sort_order: 0
};
import { beforeAll } from 'vitest';
import { init } from 'svelte-i18n';

beforeAll(() => {
	init({ fallbackLocale: 'ru', initialLocale: 'ru' });
});

function wallet(overrides: Partial<Wallet> = {}): Wallet {
	return {
		id: 'acc-1',
		name: 'Wallet',
		type: 'cash',
		bank_id: null,
		initial_balance: 0,
		balance: 0,
		balance_display: '0.00',
		status: 'active',
		is_primary: false,
		created_at: '2026-01-01T00:00:00Z',
		updated_at: '2026-01-01T00:00:00Z',
		...overrides
	};
}

describe('walletFromUIMetaRef', () => {
	it('resolves bank icon from meta banks', () => {
		expect(
			walletFromUIMetaRef(
				{ id: 'a', name: 'Yandex', type: 'bank', status: 'active', bank_id: 'bank-1' },
				[bank]
			)
		).toEqual({
			id: 'a',
			name: 'Yandex',
			type: 'bank',
			bank_id: 'bank-1',
			bank_icon: '/icons/yandex.png'
		});
	});
});

describe('walletSelectIcon', () => {
	it('maps cash wallet without bank icon', () => {
		expect(walletSelectIcon(wallet())).toEqual({
			type: 'wallet',
			walletType: 'cash',
			bankIcon: undefined
		});
	});

	it('maps bank wallet with bank icon', () => {
		expect(walletSelectIcon(wallet({ type: 'bank', bank_icon: '/icons/yandex.png' }))).toEqual({
			type: 'wallet',
			walletType: 'bank',
			bankIcon: '/icons/yandex.png'
		});
	});
});

describe('walletRefSelectIcon', () => {
	it('resolves bank icon from meta banks', () => {
		expect(walletRefSelectIcon({ type: 'bank', bank_id: 'bank-1' }, [bank])).toEqual({
			type: 'wallet',
			walletType: 'bank',
			bankIcon: '/icons/yandex.png'
		});
	});
});

describe('walletSelectOption', () => {
	it('includes value, label and icon', () => {
		expect(walletSelectOption(wallet({ id: 'a', name: 'Cash' }))).toEqual({
			value: 'a',
			label: 'Cash',
			icon: { type: 'wallet', walletType: 'cash', bankIcon: undefined }
		});
	});
});

describe('walletRefSelectOption', () => {
	it('builds option from ui meta wallet ref', () => {
		expect(
			walletRefSelectOption(
				{ id: 'a', name: 'Yandex', type: 'bank', status: 'active', bank_id: 'bank-1' },
				[bank]
			)
		).toEqual({
			value: 'a',
			label: 'Yandex',
			icon: { type: 'wallet', walletType: 'bank', bankIcon: '/icons/yandex.png' }
		});
	});
});

describe('categorySelectIcon', () => {
	it('maps category icon path', () => {
		const cat: Category = {
			id: 'c1',
			name: 'Food',
			type: 'expense',
			icon: 'food',
			sort_order: 0,
			is_primary: false,
			is_system: false,
			subcategory_count: 0,
			created_at: '2026-01-01T00:00:00Z'
		};
		expect(categorySelectIcon(cat)).toEqual({ type: 'category', icon: 'food' });
	});
});

describe('subcategorySelectIcon', () => {
	it('maps subcategory icon path', () => {
		const sub: Subcategory = {
			id: 's1',
			category_id: 'c1',
			name: 'Groceries',
			icon: 'groceries',
			sort_order: 0,
			created_at: '2026-01-01T00:00:00Z'
		};
		expect(subcategorySelectIcon(sub)).toEqual({ type: 'category', icon: 'groceries' });
	});
});

describe('bankSelectOptions', () => {
	it('puts the bank logo on the option', () => {
		expect(bankSelectOption(bank)).toEqual({
			value: 'bank-1',
			label: 'Yandex',
			icon: { type: 'bank', iconPath: '/icons/yandex.png' }
		});
		expect(bankSelectOptions([bank])).toHaveLength(1);
	});

	it('puts cash first for a deposit', () => {
		const options = depositBankSelectOptions([bank]);
		expect(options[0]).toMatchObject({ value: '', icon: { type: 'wallet', walletType: 'cash' } });
		expect(options[1]?.value).toBe('bank-1');
	});
});
