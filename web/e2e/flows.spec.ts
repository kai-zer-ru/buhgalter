import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { test, expect } from '@playwright/test';
import { selectCombobox, selectLabeledCombobox, fillTransactionForm } from './helpers/transactions';
import { waitAppReady, apiJSON, formatUTCDateTime, restoreAdminSession } from './helpers/auth';
import { expandCollapsibleSection, expectToast } from './helpers/ui';
import { createCashWallet, createExpense } from './helpers/setup-data';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const appVersion = readFileSync(path.join(__dirname, '..', '..', 'VERSION'), 'utf8').trim();

test.describe.configure({ mode: 'serial' });

let cashWalletName = '';

test('create wallet → add expense → see balance', async ({ page }) => {
	cashWalletName = `E2E Cash ${Date.now()}`;
	await page.goto('/wallets/new');
	await waitAppReady(page);
	await page.getByLabel('Название').fill(cashWalletName);
	await page.getByRole('button', { name: 'Наличные' }).click();
	await page.getByLabel('Начальный баланс').fill('1000');
	await page.getByRole('button', { name: 'Создать' }).click();
	await expect(page).not.toHaveURL(/\/wallets\/new/, { timeout: 15_000 });
	await expect(page).toHaveURL(/\/wallets\/?$/);

	await page.goto('/transactions');
	await waitAppReady(page);
	await page.getByRole('button', { name: 'Расход', exact: true }).click();
	await fillTransactionForm(page, { amount: '250', wallet: cashWalletName });
	await expect(page.getByText('250.00').first()).toBeVisible({ timeout: 10_000 });

	await page.goto('/wallets');
	await waitAppReady(page);
	await expect(page.getByRole('link', { name: new RegExp(`${cashWalletName}.*750`) })).toBeVisible({
		timeout: 10_000
	});
});

test('create income on dashboard', async ({ page }) => {
	await page.goto('/');
	await waitAppReady(page);
	await page.getByRole('button', { name: 'Доход', exact: true }).click();
	await fillTransactionForm(page, { amount: '100', wallet: cashWalletName });
	await expect(page.getByText('100.00').first()).toBeVisible({ timeout: 10_000 });
});

test('create transfer', async ({ page }) => {
	const bankWalletName = `E2E Bank ${Date.now()}`;
	await page.goto('/wallets/new');
	await waitAppReady(page);
	await page.getByLabel('Название').fill(bankWalletName);
	await page.getByRole('button', { name: 'Банковский' }).click();
	await page.getByPlaceholder('Поиск банка…').fill('Сбер');
	await page
		.getByRole('button', { name: /Сбербанк/ })
		.first()
		.click();
	await page.getByLabel('Начальный баланс').fill('500');
	await page.getByRole('button', { name: 'Создать' }).click();
	await expect(page).not.toHaveURL(/\/wallets\/new/, { timeout: 15_000 });
	await expect(page).toHaveURL(/\/wallets\/?$/);

	await page.goto('/');
	await waitAppReady(page);
	await page.getByRole('button', { name: 'Перевод', exact: true }).click();
	await selectCombobox(page, 'from-acc', { label: cashWalletName });
	await selectCombobox(page, 'to-acc', { label: bankWalletName });
	await page.locator('#tr-amount').fill('100');
	await page.getByRole('button', { name: 'Сохранить' }).click();
	await expect(page.getByText('100.00').first()).toBeVisible({ timeout: 10_000 });
});

test('import csv preview', async ({ page }) => {
	await page.goto('/settings/import');
	await waitAppReady(page);
	const fileInput = page.locator('input[type="file"]');
	await fileInput.setInputFiles(path.join(__dirname, 'fixtures', 'sample.csv'));

	await expect(page.getByText('sample.csv')).toBeVisible({ timeout: 10_000 });
	await page.getByRole('button', { name: 'Далее' }).click();
	await expect(page.getByText(/Сопоставление счетов|Всего строк|Готово к импорту/)).toBeVisible({
		timeout: 20_000
	});
});

test('export tab opens download link', async ({ page }) => {
	await page.goto('/settings/import');
	await waitAppReady(page);
	await page.getByRole('tab', { name: 'Экспорт', exact: true }).click();
	await expect(page.getByRole('button', { name: 'Скачать CSV' })).toBeVisible();
});

test('settings change theme', async ({ page }) => {
	await page.goto('/settings');
	await waitAppReady(page);
	await page.locator('#theme').getByRole('radio', { name: 'Тёмная' }).click();
	await page.getByRole('button', { name: 'Сохранить' }).click();
	await expectToast(page, 'success', 'Сохранено');

	await expect(page.locator('html')).toHaveClass(/dark/, { timeout: 10_000 });
});

test('settings change ui_style', async ({ page }) => {
	await page.goto('/settings');
	await waitAppReady(page);
	// Reset shared storageState so a prior run cannot leave material.
	await page.evaluate(() => localStorage.setItem('ui_style', 'classic'));
	await page.reload();
	await waitAppReady(page);
	await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'classic');
	// ui_style in profile form card: after theme, before Save; wipe-data stays a sibling card.
	const profileForm = page.locator('form.card');
	await expect(profileForm.locator('#ui-style')).toBeVisible();
	const fieldOrder = await profileForm.evaluate((form) =>
		[...form.querySelectorAll('#theme, #ui-style, button[type="submit"]')].map(
			(el) => (el as HTMLElement).id || (el as HTMLButtonElement).type
		)
	);
	expect(fieldOrder).toEqual(['theme', 'ui-style', 'submit']);
	await expect(profileForm.getByRole('heading', { name: 'Удалить данные' })).toHaveCount(0);
	await expect(page.locator('.card').filter({ hasText: 'Удалить данные' })).toBeVisible();

	await page.locator('#ui-style').getByRole('radio', { name: 'MaterialBased' }).click();
	// Style applies only on save, together with the rest of the profile.
	await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'classic');
	await profileForm.getByRole('button', { name: 'Сохранить' }).click();
	await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'material');
	await expect(profileForm).toHaveCSS('border-top-color', 'rgba(0, 0, 0, 0)');

	await page.reload();
	await waitAppReady(page);
	await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'material');
	await expect(page.getByText('MaterialBased', { exact: true }).first()).toBeVisible();

	await page.locator('#ui-style').getByRole('radio', { name: 'Классика' }).click();
	await page.locator('form.card').getByRole('button', { name: 'Сохранить' }).click();
	await expect(page.locator('html')).toHaveAttribute('data-ui-style', 'classic');
});

test('settings theme system follows color scheme', async ({ page }) => {
	await page.goto('/settings');
	await waitAppReady(page);
	await page.locator('#theme').getByRole('radio', { name: 'Как на устройстве' }).click();
	await page.getByRole('button', { name: 'Сохранить' }).click();
	await expectToast(page, 'success', 'Сохранено');

	await page.emulateMedia({ colorScheme: 'dark' });
	await page.reload();
	await waitAppReady(page);
	await expect(page.locator('html')).toHaveClass(/dark/, { timeout: 10_000 });

	await page.emulateMedia({ colorScheme: 'light' });
	await page.reload();
	await waitAppReady(page);
	await expect(page.locator('html')).not.toHaveClass(/dark/, { timeout: 10_000 });
});

test('create API token', async ({ page }) => {
	await page.goto('/settings/tokens');
	await waitAppReady(page);
	await page.locator('#token-name').fill('E2E Token');
	await page.getByRole('button', { name: 'Создать' }).click();
	await expect(page.getByText('API-токен создан')).toBeVisible({ timeout: 10_000 });
	await page.getByRole('button', { name: 'Закрыть' }).click();
	await expect(page.getByText('E2E Token').first()).toBeVisible();
});

test('admin create user and manual backup', async ({ page }) => {
	await page.goto('/admin/users');
	await waitAppReady(page);
	await page.getByLabel('Логин').fill('e2euser');
	await page.getByLabel('Пароль', { exact: true }).fill('userpass1');
	await page.getByLabel('Подтверждение пароля').fill('userpass1');
	await page.getByRole('button', { name: 'Создать' }).click();
	await expect(page.getByRole('cell', { name: 'e2euser' }).first()).toBeVisible({
		timeout: 10_000
	});

	await page.goto('/admin/backups');
	await waitAppReady(page);
	await page.getByRole('button', { name: 'Запустить сейчас' }).click();
	await expect(page.getByRole('button', { name: 'Создаётся бэкап…' })).toBeVisible({
		timeout: 5_000
	});
	await expect(page.getByText('Бэкап создан').first()).toBeVisible({ timeout: 15_000 });
	await expect(
		page
			.locator('table td.font-mono')
			.filter({ hasText: /\.dump$/ })
			.first()
	).toBeVisible({
		timeout: 15_000
	});
});

test('stats page shows summary and category sections', async ({ page }) => {
	const marker = `E2E stats marker ${Date.now()}`;
	const wallet = await createCashWallet(page, `E2E Stats ${Date.now()}`);
	await createExpense(page, wallet.id, '250.00', marker);

	await page.goto('/stats');
	await waitAppReady(page);
	await expect(page.getByRole('heading', { name: 'Статистика', level: 1 })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'По категориям', exact: true })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'По периодам' })).toBeVisible();

	await page.getByPlaceholder('Комментарий операции').fill(marker);
	await expect(page.getByRole('heading', { name: 'Результаты поиска' })).toBeVisible({
		timeout: 10_000
	});
	await expect(page.getByRole('row', { name: new RegExp(marker) })).toBeVisible({
		timeout: 10_000
	});
});

test('add expense category', async ({ page }) => {
	const name = `E2E Cat ${Date.now()}`;
	await page.goto('/categories');
	await waitAppReady(page);
	await page.getByPlaceholder('Название категории').fill(name);
	await page.getByRole('button', { name: 'Создать' }).click();
	await expect(page.getByText(name)).toBeVisible({ timeout: 10_000 });
});

test('create credit and pay first installment', async ({ page }) => {
	const wallet = await createCashWallet(page);
	const creditName = `E2E UI Credit ${Date.now()}`;
	const now = new Date();
	const credit = await apiJSON<{ id: string }>(page, 'POST', '/api/v2/credits', {
		name: creditName,
		principal_amount: '6000.00',
		issue_date: formatUTCDateTime(new Date(now.getTime() - 24 * 60 * 60 * 1000)),
		term_months: 3,
		interest_rate: 0,
		payment_interval: 'month',
		debit_wallet_id: wallet.id,
		added_retroactively: false,
		create_transactions: true
	});

	await page.goto(`/credits/${credit.id}`);
	await waitAppReady(page);
	await page.getByRole('button', { name: 'Оплатить' }).first().click();
	const payModal = page.getByRole('dialog');
	await payModal.getByRole('button', { name: 'Оплатить' }).click();
	await expect(page.getByText('Списан').first()).toBeVisible({ timeout: 15_000 });
});

test('create debt and settle', async ({ page }) => {
	const debtorName = `E2E UI Debtor ${Date.now()}`;
	await page.goto('/debts');
	await waitAppReady(page);
	await expect(page.getByRole('button', { name: 'Дать в долг' })).toBeVisible();
	await page.getByRole('button', { name: 'Дать в долг' }).click();
	const debtModal = page.getByRole('dialog');
	await debtModal.getByRole('textbox', { name: 'Имя должника' }).fill(debtorName);
	await debtModal.getByRole('textbox', { name: 'Сумма' }).fill('500');
	await debtModal.getByRole('button', { name: 'Создать' }).click();
	await expect(page.getByRole('cell', { name: debtorName })).toBeVisible({ timeout: 10_000 });

	const row = page.getByRole('row', { name: new RegExp(debtorName) });
	await row.getByRole('button', { name: 'Действия' }).click();
	await page.getByRole('menuitem', { name: 'Закрыть' }).click();
	const settleModal = page.getByRole('dialog');
	await settleModal.getByRole('button', { name: 'Закрыть' }).click();
	await expect(settleModal).toHaveCount(0, { timeout: 15_000 });
	await expect(page.getByRole('cell', { name: debtorName })).toHaveCount(0, { timeout: 15_000 });

	await page.getByRole('tab', { name: 'Закрытые', exact: true }).click();
	await expect(page.getByRole('cell', { name: debtorName })).toBeVisible({ timeout: 15_000 });
});

test('create recurring operation', async ({ page }) => {
	const description = `E2E Recurring ${Date.now()}`;
	await page.goto('/recurring-operations');
	await waitAppReady(page);
	await page.getByRole('button', { name: 'Добавить' }).click();
	await page.locator('#recurring-amount-create').fill('99');
	await page.locator('#recurring-description-create').fill(description);
	await selectLabeledCombobox(page, 'Счёт', { label: cashWalletName });
	await selectLabeledCombobox(page, 'Категория', { index: 0 });
	await page.getByRole('button', { name: 'Создать' }).click();
	await expect(page.getByRole('row', { name: new RegExp(description) })).toBeVisible({
		timeout: 10_000
	});
});

test('notifications settings load', async ({ page }) => {
	await page.goto('/settings/notifications');
	await waitAppReady(page);
	await expect(page.getByRole('heading', { name: 'Уведомления', level: 1 })).toBeVisible();
	await expect(
		page
			.getByRole('heading', { name: 'Ключ шифрования не настроен' })
			.or(page.locator('summary.wallet-group-summary').filter({ hasText: /^Telegram/ }))
	).toBeVisible();
});

test('notifications negative balance toggle locks template', async ({ page }) => {
	await restoreAdminSession(page);
	await apiJSON(page, 'PUT', '/api/v2/admin/settings/notification-secret', {
		notification_secret_key: '12345678901234567890123456789012'
	});

	await page.goto('/settings/notifications');
	await waitAppReady(page);
	const settingsCard = await expandCollapsibleSection(page, 'Типы уведомлений');
	const negativeBalanceRow = settingsCard
		.locator('li')
		.filter({ hasText: /^Отрицательный баланс/ });
	await expect(negativeBalanceRow).toBeVisible();
	const negativeBalanceSwitch = negativeBalanceRow.getByRole('switch');
	if (await negativeBalanceSwitch.isChecked()) {
		await negativeBalanceSwitch.click();
	}
	await settingsCard.getByRole('button', { name: 'Сохранить' }).click();
	await expectToast(page, 'success', 'Изменения сохранены.');

	await expandCollapsibleSection(page, 'Отрицательный баланс');
	await expect(
		page
			.getByTestId('notifications-template-balance_shortfall')
			.getByText(
				'Включите «Отрицательный баланс» в блоке «Типы уведомлений», чтобы редактировать шаблон.'
			)
	).toBeVisible();
	await expect(page.locator('#tpl-balance_shortfall')).toBeDisabled();
});

test('notifications debt toggle locks template', async ({ page }) => {
	await restoreAdminSession(page);
	await apiJSON(page, 'PUT', '/api/v2/admin/settings/notification-secret', {
		notification_secret_key: '12345678901234567890123456789012'
	});

	await page.goto('/settings/notifications');
	await waitAppReady(page);

	const settingsCard = await expandCollapsibleSection(page, 'Типы уведомлений');
	const debtSwitch = settingsCard
		.locator('li')
		.filter({ hasText: /^Долги/ })
		.getByRole('switch');
	if (await debtSwitch.isChecked()) {
		await debtSwitch.click();
	}
	await settingsCard.getByRole('button', { name: 'Сохранить' }).click();
	await expectToast(page, 'success', 'Изменения сохранены.');

	await expandCollapsibleSection(page, 'Просроченный долг');
	const debtTemplateCard = page.getByTestId('notifications-template-debt_overdue');
	await expect(
		debtTemplateCard.getByText(
			'Включите «Долги» в блоке «Типы уведомлений», чтобы редактировать шаблон.'
		)
	).toBeVisible();
	await expect(page.locator('#tpl-debt_overdue')).toBeDisabled();
});

test('notifications savings template labels are translated', async ({ page }) => {
	await restoreAdminSession(page);
	await apiJSON(page, 'PUT', '/api/v2/admin/settings/notification-secret', {
		notification_secret_key: '12345678901234567890123456789012'
	});

	await page.goto('/settings/notifications');
	await waitAppReady(page);

	const labels: Record<string, string> = {
		savings_goal_near: 'Приближение к цели накопления',
		savings_goal_reached: 'Цель накопления достигнута',
		savings_deadline_soon: 'Срок накопления скоро',
		savings_deadline_passed: 'Срок накопления прошёл'
	};
	for (const [trigger, label] of Object.entries(labels)) {
		const card = page.getByTestId(`notifications-template-${trigger}`);
		await expect(card).toBeVisible();
		await expect(card.getByText(label, { exact: true })).toBeVisible();
		await expect(card.getByText(`settings.notifications.trigger.${trigger}`)).toHaveCount(0);
	}
});

test('admin diagnostics loads', async ({ page }) => {
	await page.goto('/admin/diagnostics');
	await waitAppReady(page);
	await expect(page.getByRole('heading', { name: 'Диагностика', level: 2 })).toBeVisible();
	await expect(page.getByRole('cell', { name: 'app_version', exact: true })).toBeVisible();
	const versionRow = page
		.getByRole('row')
		.filter({ has: page.getByRole('cell', { name: 'app_version', exact: true }) });
	await expect(versionRow.getByRole('cell').nth(1)).toHaveText(appVersion);
});

test('password reset request on login page', async ({ page }) => {
	await page.context().clearCookies();
	await page.goto('/login');
	await page.getByRole('button', { name: 'Запросить сброс пароля' }).click();
	await page.getByRole('dialog').locator('input').fill('admin');
	await page.getByRole('button', { name: 'Отправить запрос' }).click();
	await expect(page.getByText('Запрос отправлен')).toBeVisible({ timeout: 10_000 });

	// Ack so later tests do not keep the admin password-reset banner.
	await restoreAdminSession(page);
	const pending = await apiJSON<{ id: string }[]>(
		page,
		'GET',
		'/api/v2/admin/password-reset-requests'
	);
	for (const req of pending) {
		await apiJSON(page, 'POST', `/api/v2/admin/password-reset-requests/${req.id}/ack`);
	}
});
