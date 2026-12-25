import { beforeEach, describe, expect, it } from 'vitest';
import {
	clearInterceptSettingsForTests,
	emptyInterceptSettings,
	loadInterceptSettings,
	saveInterceptSettings,
	normalizeLast4,
	setWalletBankBinding
} from './settings';

describe('intercept settings', () => {
	beforeEach(() => {
		clearInterceptSettingsForTests();
	});

	it('normalizes last4', () => {
		expect(normalizeLast4('*1234')).toBe('1234');
		expect(normalizeLast4('12')).toBe('12');
	});

	it('persists enabled independently of bindings', () => {
		saveInterceptSettings('u1', {
			enabled: true,
			shadeNotifications: true,
			bankBindings: [
				{
					bankId: 'tinkoff',
					packageName: 'com.idamob.tinkoff.android',
					walletId: 'acc-1'
				}
			],
			cardBindings: [{ bankId: 'tinkoff', last4: '4321', walletId: 'acc-2' }]
		});
		saveInterceptSettings('u1', {
			...loadInterceptSettings('u1'),
			enabled: false
		});
		const again = loadInterceptSettings('u1');
		expect(again.enabled).toBe(false);
		expect(again.shadeNotifications).toBe(true);
		expect(again.bankBindings).toHaveLength(1);
		expect(again.cardBindings[0].last4).toBe('4321');
	});

	it('defaults shadeNotifications to on for new settings', () => {
		expect(loadInterceptSettings('never-saved').shadeNotifications).toBe(true);
		expect(emptyInterceptSettings().shadeNotifications).toBe(true);
	});

	it('treats missing shadeNotifications as on when loading legacy JSON', () => {
		// writeStorage falls back to memory when localStorage is absent (vitest node).
		const key = 'buhgalter.notification_intercept.settings.v1:u-shade';
		const g = globalThis as { localStorage?: Storage; __mem?: Map<string, string> };
		const mem = new Map<string, string>();
		mem.set(key, JSON.stringify({ enabled: true, bankBindings: [], cardBindings: [] }));
		const prev = g.localStorage;
		g.localStorage = {
			getItem: (k: string) => mem.get(k) ?? null,
			setItem: (k: string, v: string) => {
				mem.set(k, v);
			},
			removeItem: (k: string) => {
				mem.delete(k);
			},
			clear: () => mem.clear(),
			key: () => null,
			length: 0
		} as Storage;
		try {
			expect(loadInterceptSettings('u-shade').shadeNotifications).toBe(true);
		} finally {
			if (prev === undefined) delete g.localStorage;
			else g.localStorage = prev;
		}
	});

	it('persists shadeNotifications off', () => {
		saveInterceptSettings('u1', {
			enabled: true,
			shadeNotifications: false,
			bankBindings: [],
			cardBindings: []
		});
		expect(loadInterceptSettings('u1').shadeNotifications).toBe(false);
	});

	it('isolates users', () => {
		saveInterceptSettings('u1', {
			enabled: true,
			shadeNotifications: true,
			bankBindings: [],
			cardBindings: []
		});
		expect(loadInterceptSettings('u2').enabled).toBe(false);
	});

	it('allows the same bank on several wallets', () => {
		const pkg = 'com.idamob.tinkoff.android';
		let bindings = setWalletBankBinding([], 'acc-1', { bankId: 'tinkoff', packageName: pkg });
		bindings = setWalletBankBinding(bindings, 'acc-2', { bankId: 'tinkoff', packageName: pkg });
		bindings = setWalletBankBinding(bindings, 'acc-3', { bankId: 'tinkoff', packageName: pkg });
		expect(bindings).toEqual([
			{ bankId: 'tinkoff', packageName: pkg, walletId: 'acc-1' },
			{ bankId: 'tinkoff', packageName: pkg, walletId: 'acc-2' },
			{ bankId: 'tinkoff', packageName: pkg, walletId: 'acc-3' }
		]);
	});

	it('replaces bank for one wallet without clearing siblings', () => {
		const tinkoffPkg = 'com.idamob.tinkoff.android';
		const sberPkg = 'ru.sberbankmobile';
		let bindings = [
			{ bankId: 'tinkoff', packageName: tinkoffPkg, walletId: 'acc-1' },
			{ bankId: 'tinkoff', packageName: tinkoffPkg, walletId: 'acc-2' }
		];
		bindings = setWalletBankBinding(bindings, 'acc-2', {
			bankId: 'sberbank',
			packageName: sberPkg
		});
		expect(bindings).toEqual([
			{ bankId: 'tinkoff', packageName: tinkoffPkg, walletId: 'acc-1' },
			{ bankId: 'sberbank', packageName: sberPkg, walletId: 'acc-2' }
		]);
	});

	it('clears binding for one wallet', () => {
		const pkg = 'com.idamob.tinkoff.android';
		const bindings = setWalletBankBinding(
			[
				{ bankId: 'tinkoff', packageName: pkg, walletId: 'acc-1' },
				{ bankId: 'tinkoff', packageName: pkg, walletId: 'acc-2' }
			],
			'acc-1',
			null
		);
		expect(bindings).toEqual([{ bankId: 'tinkoff', packageName: pkg, walletId: 'acc-2' }]);
	});
});
