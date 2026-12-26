import { test, expect, type Page } from '@playwright/test';
import { apiJSON, waitAppReady } from './helpers/auth';
import { fillTransactionForm } from './helpers/transactions';

async function pickCalendarDate(page: Page, id: string, year: number, month: number, day: number) {
	await page.locator(`#${id}`).click();
	const panel = page.locator('.popover-panel').last();
	await panel.locator('.mb-2 button.text-sm').click();
	await panel.locator('.mb-2 button.text-sm').click();
	await panel.getByRole('button', { name: String(year), exact: true }).click();
	await panel
		.locator('.grid.grid-cols-3 button')
		.nth(month - 1)
		.click();
	await panel
		.locator('.datetime-day-btn:not(.datetime-day-muted)')
		.filter({ hasText: new RegExp(`^${day}$`) })
		.click();
}

test('deposit: create wallet, show deposit group, post interest for a period', async ({ page }) => {
	const unique = Date.now();
	const name = `E2E Deposit ${unique}`;

	await page.goto('/wallets/new');
	await waitAppReady(page);
	await page.locator('#name').fill(name);
	await page.getByRole('button', { name: 'Накопление' }).click();
	await expect(page.locator('#bank-search + div').getByRole('button').first()).toHaveText(
		'Наличные'
	);
	await page.getByRole('button', { name: 'Сбербанк' }).click();
	await pickCalendarDate(page, 'opened-on', 2026, 1, 15);
	await page.locator('#target-amount').fill('160000');
	await page.locator('#interest-rate').fill('12');
	await page.locator('#balance').fill('1000');
	await page.getByRole('button', { name: 'Создать' }).click();
	await expect(page.getByText(name)).toBeVisible({ timeout: 10_000 });

	await page.goto('/wallets');
	await waitAppReady(page);
	await expect(page.getByText('Накопления')).toBeVisible();
	await expect(page.getByRole('link', { name: new RegExp(name) }).locator('img')).toHaveAttribute(
		'src',
		/sberbank/
	);
	await page.getByText(name).click();
	await waitAppReady(page);
	await expect(page.locator('img[src*="sberbank"]')).toBeVisible();
	await expect(page.getByText('Дата открытия')).toBeVisible();
	await expect(page.getByText('160 000.00')).toBeVisible();
	await expect(page.getByText('Ставка - 12 % годовых')).toBeVisible();
	await expect(page.getByText('Каждый день')).toHaveCount(0);
	await expect(page.getByText('Раз в месяц')).toBeVisible();
	await expect(page.getByText('История ставок')).toBeVisible();
	await expect(page.getByText('12%')).toHaveCount(1);
	await expect(page.locator('input[type="date"]')).toHaveCount(0);
	await expect(page.getByRole('button', { name: 'Доход', exact: true })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Расход', exact: true })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Перевод', exact: true })).toBeVisible();

	await page.getByRole('button', { name: 'Расход', exact: true }).click();
	await fillTransactionForm(page, { amount: '25', wallet: name });
	await expect(page.getByText('25.00').first()).toBeVisible({ timeout: 10_000 });

	await page.getByRole('button', { name: 'Действия' }).click();
	await page.getByRole('menuitem', { name: 'Редактировать' }).click();
	await expect(page.locator('#deposit-opened-on')).toBeVisible();
	await page.setViewportSize({ width: 1280, height: 720 });
	const editTops = await page
		.locator('form.space-y-3 .input')
		.evaluateAll((els) => els.map((el) => el.getBoundingClientRect().top));
	expect(editTops.length).toBeGreaterThanOrEqual(9);
	for (let i = 0; i + 2 < 9; i += 3) {
		expect(Math.abs(editTops[i] - editTops[i + 1])).toBeLessThan(1);
		expect(Math.abs(editTops[i] - editTops[i + 2])).toBeLessThan(1);
	}
	await expect(page.getByText('Действует с')).toHaveCount(0);
	await pickCalendarDate(page, 'deposit-opened-on', 2026, 1, 10);
	await page.getByRole('button', { name: 'Сохранить' }).click();
	await expect(page.getByText('10.01.2026')).toBeVisible({ timeout: 10_000 });
	await expect(page.getByText('История ставок')).toBeVisible();
	await expect(page.getByText('Получено процентов')).toBeVisible();

	await page.getByRole('button', { name: 'Добавить проценты за период' }).click();
	const dialog = page.getByRole('dialog', { name: 'Добавить проценты за период' });
	await expect(dialog).toBeVisible();
	await pickCalendarDate(page, 'deposit-interest-from', 2026, 1, 11);
	await pickCalendarDate(page, 'deposit-interest-to', 2026, 1, 11);
	await dialog.getByRole('button', { name: 'Начислить' }).click();
	await expect(page.getByText('Проценты')).toBeVisible({ timeout: 10_000 });

	const dash = await apiJSON<{
		totals_by_currency?: { currency: string; total_balance_display: string }[];
		deposits_summary: { total_balance_display: string } | null;
	}>(page, 'GET', '/api/v2/dashboard');
	expect(dash.deposits_summary).not.toBeNull();
	expect(dash.totals_by_currency?.[0]?.total_balance_display).toBeTruthy();
	await page.goto('/');
	await waitAppReady(page);
	const totalCard = page
		.locator('.card')
		.filter({ hasText: /^Итого/ })
		.first();
	await expect(totalCard).toContainText(dash.totals_by_currency![0].total_balance_display);
	const depositsCard = page
		.locator('.card')
		.filter({ hasText: /^Накопления/ })
		.first();
	await expect(depositsCard).toContainText(dash.deposits_summary!.total_balance_display);
});
