import { test, expect, type Page } from '@playwright/test';
import { apiJSON, waitAppReady } from './helpers/auth';
import { fillTransactionForm } from './helpers/transactions';

async function openWalletPage(page: Page) {
	const wallet = await apiJSON<{ id: string; name: string }>(page, 'POST', '/api/v2/wallets', {
		name: `E2E Wallet Actions ${Date.now()}`,
		type: 'cash',
		initial_balance: '1000.00'
	});
	await page.goto(`/wallets/${wallet.id}`);
	await waitAppReady(page);
	return { wallet, header: page.locator('.card').first() };
}

test.describe('wallet page — operation entry points', () => {
	test('desktop: icon buttons in header, not in menu', async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 720 });
		const { header } = await openWalletPage(page);

		await expect(header.getByRole('button', { name: 'Доход', exact: true })).toBeVisible();
		await expect(header.getByRole('button', { name: 'Расход', exact: true })).toBeVisible();
		await expect(header.getByRole('button', { name: 'Перевод', exact: true })).toBeVisible();

		await header.getByRole('button', { name: 'Действия' }).click();
		await expect(page.getByRole('menuitem', { name: 'Доход' })).toHaveCount(0);
		await expect(page.getByRole('menuitem', { name: 'Расход' })).toHaveCount(0);
		await expect(page.getByRole('menuitem', { name: 'Перевод' })).toHaveCount(0);
		await expect(page.getByRole('menuitem', { name: 'Редактировать' })).toBeVisible();
	});

	test('mobile: icon buttons hidden, operations in header menu', async ({ page }) => {
		await page.setViewportSize({ width: 390, height: 844 });
		const { wallet, header } = await openWalletPage(page);

		await expect(header.getByRole('button', { name: 'Доход', exact: true })).toBeHidden();
		await expect(header.getByRole('button', { name: 'Расход', exact: true })).toBeHidden();
		await expect(header.getByRole('button', { name: 'Перевод', exact: true })).toBeHidden();

		await header.getByRole('button', { name: 'Действия' }).click();
		await expect(page.getByRole('menuitem', { name: 'Расход' })).toBeVisible();
		await page.getByRole('menuitem', { name: 'Расход' }).click();

		await fillTransactionForm(page, { amount: '50', wallet: wallet.name });
		// Desktop table is first in DOM but hidden on mobile viewport — assert the mobile card.
		await expect(page.locator('div.md\\:hidden').getByText('50.00').first()).toBeVisible({
			timeout: 10_000
		});
	});

	test('wallet page expense form preselects current wallet', async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 720 });
		const { wallet, header } = await openWalletPage(page);

		await header.getByRole('button', { name: 'Расход', exact: true }).click();
		const dialog = page.getByRole('dialog');
		await expect(dialog).toBeVisible();
		await expect(page.locator('#tx-wallet')).toContainText(wallet.name);
	});

	test('wallet page transfer form preselects current wallet as from', async ({ page }) => {
		await page.setViewportSize({ width: 1280, height: 720 });
		const tag = Date.now();
		const primary = await apiJSON<{ id: string; name: string }>(page, 'POST', '/api/v2/wallets', {
			name: `E2E Primary ${tag}`,
			type: 'cash',
			initial_balance: '100.00'
		});
		const viewed = await apiJSON<{ id: string; name: string }>(page, 'POST', '/api/v2/wallets', {
			name: `E2E Cash View ${tag}`,
			type: 'cash',
			initial_balance: '200.00'
		});
		await apiJSON(page, 'POST', `/api/v2/wallets/${primary.id}/primary`, {});

		await page.goto(`/wallets/${viewed.id}`);
		await waitAppReady(page);

		await page.getByRole('button', { name: 'Перевод', exact: true }).click();
		const dialog = page.getByRole('dialog');
		await expect(dialog).toBeVisible();
		await expect(page.locator('#from-acc')).toContainText(viewed.name);
		await expect(page.locator('#from-acc')).not.toContainText(primary.name);
	});
});
