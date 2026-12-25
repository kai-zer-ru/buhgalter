import { test, expect } from '@playwright/test';
import { waitAppReady } from './helpers/auth';
import { createCashWallet, createCreditCardWallet, createTransfer } from './helpers/setup-data';
import { confirmDialog, openRowActions, rowMenuAction } from './helpers/ui';

test('wallets list: section headings for wallet groups', async ({ page }) => {
	const unique = Date.now();
	await createCashWallet(page, `E2E My Funds ${unique}`);
	await createCreditCardWallet(page, `E2E Credit Funds ${unique}`);

	await page.goto('/wallets');
	await waitAppReady(page);

	await expect(page.getByRole('heading', { name: /Мои средства/ })).toBeVisible();
	await expect(page.getByRole('heading', { name: /Кредитные средства/ })).toBeVisible();
});

test('wallets list: edit name inline', async ({ page }) => {
	const unique = Date.now();
	const wallet = await createCashWallet(page, `E2E Rename Me ${unique}`);
	const newName = `E2E Renamed ${unique}`;

	await page.goto('/wallets');
	await waitAppReady(page);

	const card = page.locator('.card').filter({ hasText: wallet.name }).first();
	await rowMenuAction(page, card, 'Редактировать');
	const nameInput = page.locator(`#edit-name-${wallet.id}`);
	await nameInput.fill(newName);
	await nameInput
		.locator('xpath=ancestor::form[1]')
		.getByRole('button', { name: 'Сохранить' })
		.click();

	await expect(page.getByText(newName)).toBeVisible({ timeout: 10_000 });
});

test('wallets list: make primary wallet', async ({ page }) => {
	const unique = Date.now();
	const primary = await createCashWallet(page, `E2E Primary Target ${unique}`);
	await createCashWallet(page, `E2E Non Primary ${unique}`);

	await page.goto('/wallets');
	await waitAppReady(page);

	const card = page.locator('.card').filter({ hasText: primary.name });
	await rowMenuAction(page, card, 'Сделать основным');
	await expect(card.getByLabel('Основной счёт')).toBeVisible({ timeout: 10_000 });
});

test('wallets list: archive removes card', async ({ page }) => {
	const target = await createCashWallet(page, `E2E Archive Target ${Date.now()}`);
	const wallet = await createCashWallet(page, `E2E Archive Me ${Date.now()}`);

	await page.goto('/wallets');
	await waitAppReady(page);

	const card = page.locator('.card').filter({ hasText: wallet.name });
	await rowMenuAction(page, card, 'Архивировать');

	const { selectLabeledCombobox } = await import('./helpers/combobox');
	await selectLabeledCombobox(page, 'Перевести на счёт', { label: target.name });
	await confirmDialog(page, 'Архивировать');

	await expect(page.getByText(wallet.name)).toHaveCount(0, { timeout: 10_000 });
	const targetCard = page.locator('.card').filter({ hasText: target.name });
	await expect(targetCard.getByText(/2[\s\u00a0]000/)).toBeVisible({ timeout: 10_000 });
});

test('wallet detail: edit via header menu', async ({ page }) => {
	const unique = Date.now();
	const wallet = await createCashWallet(page, `E2E Detail Edit ${unique}`);
	const newName = `E2E Detail Renamed ${unique}`;

	await page.goto(`/wallets/${wallet.id}`);
	await waitAppReady(page);

	const header = page.locator('.card').first();
	await header.getByRole('button', { name: 'Действия' }).click();
	await page.getByRole('menuitem', { name: 'Редактировать' }).click();
	await header.locator('input').first().fill(newName);
	await header.getByRole('button', { name: 'Сохранить' }).click();

	await expect(page.getByRole('heading', { name: newName })).toBeVisible({ timeout: 10_000 });
});

test('wallet detail: delete wallet redirects to deleted tab', async ({ page }) => {
	const target = await createCashWallet(page, `E2E Delete Target ${Date.now()}`);
	const wallet = await createCashWallet(page, `E2E Delete Me ${Date.now()}`);

	await page.goto(`/wallets/${wallet.id}`);
	await waitAppReady(page);

	const header = page.locator('.card').first();
	await header.getByRole('button', { name: 'Действия' }).click();
	await page.getByRole('menuitem', { name: 'Удалить' }).click();

	const { selectLabeledCombobox } = await import('./helpers/combobox');
	await selectLabeledCombobox(page, 'Перевести на счёт', { label: target.name });
	await confirmDialog(page);

	await expect(page).toHaveURL(/\/wallets\?status=deleted/, { timeout: 15_000 });
	await expect(page.getByRole('tab', { name: 'Удалённые', selected: true })).toBeVisible();
	await expect(page.getByText(wallet.name)).toBeVisible();

	await page.getByRole('link', { name: wallet.name }).click();
	await waitAppReady(page);

	const txRow = page.locator('tbody tr').first();
	await expect(txRow).toBeVisible({ timeout: 10_000 });
	await openRowActions(txRow);
	await expect(page.getByRole('menuitem', { name: 'Повторить' })).toBeVisible();
	await expect(page.getByRole('menuitem', { name: 'Изменить' })).toHaveCount(0);
	await expect(page.getByRole('menuitem', { name: 'Удалить' })).toHaveCount(0);
});

test('dashboard: click wallet card opens wallet page', async ({ page }) => {
	const wallet = await createCashWallet(page, `E2E Dashboard Nav ${Date.now()}`);

	await page.goto('/');
	await waitAppReady(page);
	await page.getByRole('link', { name: new RegExp(wallet.name) }).click();
	await waitAppReady(page);

	await expect(page).toHaveURL(new RegExp(`/wallets/${wallet.id}`));
	await expect(page.getByRole('heading', { name: wallet.name })).toBeVisible();
});

test('wallet detail: transfer counterparty links open correct wallet', async ({ page }) => {
	const from = await createCashWallet(page, `E2E Xfer From ${Date.now()}`);
	const to = await createCashWallet(page, `E2E Xfer To ${Date.now()}`);
	const amount = '75.00';
	await createTransfer(page, from.id, to.id, amount);

	await page.goto(`/wallets/${to.id}`);
	await waitAppReady(page);
	const incomingRow = page.getByRole('row').filter({ hasText: amount });
	await incomingRow.getByRole('link', { name: from.name, exact: true }).click();
	await waitAppReady(page);
	await expect(page).toHaveURL(new RegExp(`/wallets/${from.id}(?:\\?|$)`));
	await expect(page.getByRole('heading', { name: from.name })).toBeVisible();

	await page.goto(`/wallets/${from.id}`);
	await waitAppReady(page);
	const outgoingRow = page.getByRole('row').filter({ hasText: amount });
	await outgoingRow.getByRole('link', { name: to.name, exact: true }).click();
	await waitAppReady(page);
	await expect(page).toHaveURL(new RegExp(`/wallets/${to.id}(?:\\?|$)`));
	await expect(page.getByRole('heading', { name: to.name })).toBeVisible();
});
