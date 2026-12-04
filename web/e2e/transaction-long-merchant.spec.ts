import { test, expect } from '@playwright/test';
import { apiJSON, formatUTCDateTime, waitAppReady } from './helpers/auth';
import { createCashAccount } from './helpers/setup-data';
import { selectCombobox } from './helpers/transactions';

test('long merchant name truncates and the row menu stays aligned', async ({ page }) => {
	const tag = Date.now();
	const longName = `ОБЩЕСТВО С ОГРАНИЧЕННОЙ ОТВЕТСТВЕННОСТЬЮ «НАРОДНЫЙ ПЛЮС» ${tag} `
		.repeat(3)
		.trim();
	const shortName = `Лавка ${tag}`;
	const longComment = `Комментарий к операции ${tag} `.repeat(4).trim();
	const account = await createCashAccount(page, `Касса ${tag}`);
	const spentAt = formatUTCDateTime(new Date());
	await apiJSON(page, 'POST', '/api/v1/transactions', {
		account_id: account.id,
		type: 'expense',
		amount: '10.00',
		merchant_name: shortName,
		transaction_date: spentAt
	});
	await apiJSON(page, 'POST', '/api/v1/transactions', {
		account_id: account.id,
		type: 'expense',
		amount: '11.00',
		merchant_name: longName,
		description: longComment,
		transaction_date: spentAt
	});

	await page.setViewportSize({ width: 1280, height: 800 });
	await page.goto('/transactions');
	await waitAppReady(page);
	await selectCombobox(page, 'tx-filter-account', { label: account.name });

	const table = page.locator('table');
	const longLabel = table.getByTitle(longName);
	const shortLabel = table.getByTitle(shortName);
	const comment = table.getByTitle(longComment);
	await expect(longLabel).toBeVisible();
	await expect(shortLabel).toBeVisible();
	await expect(comment).toBeVisible();

	const clipped = await longLabel.evaluate((el) => {
		const style = getComputedStyle(el);
		return {
			textOverflow: style.textOverflow,
			whiteSpace: style.whiteSpace,
			clipped: el.scrollWidth > el.clientWidth + 1
		};
	});
	expect(clipped.textOverflow).toBe('ellipsis');
	expect(clipped.whiteSpace).toBe('nowrap');
	expect(clipped.clipped).toBe(true);
	const commentClipped = await comment.evaluate((el) => el.scrollWidth > el.clientWidth + 1);
	expect(commentClipped).toBe(true);

	const longMenu = page
		.getByRole('row')
		.filter({ has: page.getByTitle(longName) })
		.getByRole('button', { name: 'Действия' });
	const shortMenu = page
		.getByRole('row')
		.filter({ has: page.getByTitle(shortName) })
		.getByRole('button', { name: 'Действия' });
	const [longBox, shortBox] = await Promise.all([longMenu.boundingBox(), shortMenu.boundingBox()]);
	expect(longBox).toBeTruthy();
	expect(shortBox).toBeTruthy();
	expect(Math.abs(longBox!.x - shortBox!.x)).toBeLessThan(2);

	const scroller = page.locator('div.md\\:overflow-x-auto').filter({ has: longLabel });
	await expect(scroller).toBeVisible();
	const scrollerBox = await scroller.boundingBox();
	expect(scrollerBox).toBeTruthy();
	expect(longBox!.x + longBox!.width).toBeLessThanOrEqual(scrollerBox!.x + scrollerBox!.width + 1);
	const scrolls = await scroller.evaluate((el) => el.scrollWidth > el.clientWidth + 2);
	expect(scrolls).toBe(false);
});
