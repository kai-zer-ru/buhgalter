import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test, expect } from '@playwright/test';
import { login, apiJSON, restoreAdminSession, waitAppReady } from './helpers/auth';
import { advanceImportToPreview, commitImportFromPreview } from './helpers/import';
import { createCashWallet, createIncome } from './helpers/setup-data';
import {
	confirmDialog,
	expectToast,
	expandCollapsibleSection,
	rowMenuAction,
	waitToastGone
} from './helpers/ui';
import {
	fillEditTxAmount,
	fillTransactionForm,
	selectCombobox,
	selectLabeledCombobox
} from './helpers/transactions';

test('login with valid credentials', async ({ page }) => {
	await page.context().clearCookies();
	await login(page);
	await expect(page).toHaveURL(/\/(\?.*)?$/);
	await expect(page.locator('header')).toBeVisible();
});

test('setup redirects when already configured', async ({ page }) => {
	await page.context().clearCookies();
	await page.goto('/setup');
	await expect(page.getByText('Загрузка…')).toHaveCount(0, { timeout: 20_000 });
	await expect(page).not.toHaveURL(/\/setup\/?$/);
});

async function mockUnconfiguredSetup(
	page: import('@playwright/test').Page,
	candidates: { filename: string }[] = []
) {
	const state = { configured: false };
	await page.route('**/api/v2/setup/status', async (route) => {
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify({
				configured: state.configured,
				database: 'PostgreSQL',
				registration_enabled: false,
				external_url: '',
				user_data_empty: !state.configured,
				v1_import_candidates: state.configured ? [] : candidates
			})
		});
	});
	return state;
}

test('unconfigured root opens setup instead of login', async ({ page }) => {
	await page.context().clearCookies();
	await mockUnconfiguredSetup(page);
	await page.goto('/');
	await expect(page).toHaveURL(/\/setup\/?$/, { timeout: 20_000 });
	await expect(page.getByRole('heading', { name: 'Создайте администратора' })).toBeVisible();
});

test('old db import opens login when setup completes', async ({ page }) => {
	await page.context().clearCookies();
	const setup = await mockUnconfiguredSetup(page, [{ filename: 'buhgalter.db' }]);
	let restorePosted = false;
	await page.route('**/api/v2/setup/restore', async (route) => {
		setup.configured = true;
		restorePosted = true;
		await route.fulfill({
			status: 202,
			contentType: 'application/json',
			body: JSON.stringify({
				id: 'restore-job-1',
				status: 'queued',
				source: 'setup',
				created_at: '2026-01-01T00:00:00Z'
			})
		});
	});
	await page.routeWebSocket('**/api/v2/restore/ws', (ws) => {
		ws.send(
			JSON.stringify({
				v: 1,
				type: 'hello'
			})
		);
		if (!restorePosted) return;
		ws.send(
			JSON.stringify({
				v: 1,
				type: 'restore.done',
				job_id: 'restore-job-1',
				status: 'done',
				source: 'setup',
				configured: true
			})
		);
	});
	await page.goto('/setup');
	await page.getByRole('button', { name: 'Импортировать' }).click();
	await expect(page).toHaveURL(/\/login\/?$/, { timeout: 20_000 });
	await expect(page.getByRole('heading', { name: 'Вход' })).toBeVisible();
});

test('setup restore in progress stays locked after reload', async ({ page }) => {
	await page.context().clearCookies();
	await page.route('**/api/v2/setup/status', async (route) => {
		await route.fulfill({
			status: 200,
			contentType: 'application/json',
			body: JSON.stringify({
				configured: false,
				database: 'PostgreSQL',
				registration_enabled: false,
				external_url: '',
				user_data_empty: true,
				v1_import_candidates: [{ filename: 'buhgalter.db' }],
				restore_running: true,
				restore_job: {
					id: 'restore-job-reload',
					status: 'running',
					source: 'setup',
					created_at: '2026-01-01T00:00:00Z'
				}
			})
		});
	});
	await page.routeWebSocket('**/api/v2/restore/ws', (ws) => {
		ws.send(JSON.stringify({ v: 1, type: 'hello' }));
		ws.send(
			JSON.stringify({
				v: 1,
				type: 'restore.progress',
				job_id: 'restore-job-reload',
				status: 'running',
				source: 'setup'
			})
		);
	});
	await page.goto('/setup');
	await expect(page.getByRole('button', { name: 'Восстановление…' })).toBeDisabled();
	await expect(page.getByRole('button', { name: 'Импортировать' })).toBeDisabled();
	await expect(page.getByRole('button', { name: 'Завершить настройку' })).toBeDisabled();
});

test('already configured restore opens login instead of staying on setup', async ({ page }) => {
	await page.context().clearCookies();
	const setup = await mockUnconfiguredSetup(page, [{ filename: 'buhgalter.db' }]);
	await page.route('**/api/v2/setup/restore', async (route) => {
		setup.configured = true;
		await route.fulfill({
			status: 409,
			contentType: 'application/json',
			body: JSON.stringify({
				error: {
					code: 'ALREADY_CONFIGURED',
					message: 'Начальная настройка уже выполнена'
				}
			})
		});
	});
	await page.goto('/setup');
	await page.getByRole('button', { name: 'Импортировать' }).click();
	await expect(page).toHaveURL(/\/login\/?$/, { timeout: 20_000 });
	await expect(page.getByText('Начальная настройка уже выполнена')).toHaveCount(0);
});

test('register creates wallet when registration is enabled', async ({ page }) => {
	const tag = Date.now();
	await restoreAdminSession(page);
	await apiJSON(page, 'PUT', '/api/v2/admin/features', {
		registration: true
	});

	await page.context().clearCookies();
	await page.goto('/register');
	await expect(page.getByRole('heading', { name: 'Регистрация' })).toBeVisible();

	const loginName = `e2ereg${tag}`;
	await page.locator('#login').fill(loginName);
	await page.locator('#display').fill(`E2E Reg ${tag}`);
	await page.locator('#password').fill('Regpass1');
	await page.locator('#password-confirm').fill('Regpass1');
	await page.getByRole('button', { name: 'Создать аккаунт' }).click();

	await expect(page).toHaveURL(/\/login/, { timeout: 10_000 });

	await restoreAdminSession(page);
	const users = await apiJSON<{ id: string; login: string; status: string }[]>(
		page,
		'GET',
		'/api/v2/admin/users'
	);
	const created = users.find((u) => u.login === loginName);
	expect(created).toBeTruthy();
	await apiJSON(page, 'PUT', `/api/v2/admin/users/${created!.id}/status`, { status: 'active' });

	await page.context().clearCookies();
	await page.goto('/login');
	await page.locator('#login').fill(loginName);
	await page.locator('#password').fill('Regpass1');
	await page.getByRole('button', { name: 'Войти' }).click();

	await waitAppReady(page);
	await expect(page).toHaveURL(/\/(\?.*)?$/);
	await expect(page.getByRole('button', { name: 'Выйти' })).toBeVisible({ timeout: 10_000 });
	await page.goto('/settings');
	await waitAppReady(page);
	await expect(page.locator('#display')).toHaveValue(`E2E Reg ${tag}`);

	await restoreAdminSession(page);
	await apiJSON(page, 'PUT', '/api/v2/admin/features', {
		registration: false
	});
});

test('admin root saves system settings', async ({ page }) => {
	await page.goto('/admin');
	await waitAppReady(page);
	await expect(page.locator('#external')).toBeVisible();

	await page.locator('#external').fill('https://e2e.example.com');
	await page
		.locator('form.card')
		.first()
		.getByRole('button', { name: 'Сохранить', exact: true })
		.click();
	await expectToast(page, 'success', 'Сохранено');
	await waitToastGone(page, 'success', 'Сохранено');

	await page.locator('#external').fill('');
	await page
		.locator('form.card')
		.first()
		.getByRole('button', { name: 'Сохранить', exact: true })
		.click();
	await expectToast(page, 'success', 'Сохранено');
});

test('create credit from credits list UI', async ({ page }) => {
	const tag = Date.now();
	const wallet = await createCashWallet(page, `E2E Credit UI Acc ${tag}`);
	const creditName = `E2E UI Credit ${tag}`;

	await page.goto('/credits');
	await waitAppReady(page);
	await page.getByRole('button', { name: 'Добавить' }).click();

	const modal = page.getByRole('dialog');
	await expect(modal.getByRole('heading', { name: 'Новый кредит' })).toBeVisible();
	await modal.getByRole('textbox', { name: 'Название' }).fill(creditName);
	await modal.getByRole('textbox', { name: 'Сумма кредита' }).fill('5000');
	await selectLabeledCombobox(page, 'Счёт списания', { label: wallet.name });
	await expect(modal.getByText(/Сумма:\s*\d/)).toBeVisible({ timeout: 15_000 });
	await modal.getByRole('button', { name: 'Сохранить' }).click();
	await expect(modal).toHaveCount(0, { timeout: 15_000 });

	await expect(page.getByRole('link', { name: creditName })).toBeVisible({ timeout: 15_000 });
});

test('edit income on /transactions', async ({ page }) => {
	const tag = Date.now();
	const wallet = await createCashWallet(page, `E2E Inc Edit ${tag}`);
	const description = `E2E income edit ${tag}`;
	await createIncome(page, wallet.id, '145.50', description);

	await page.goto('/transactions');
	await waitAppReady(page);
	await selectCombobox(page, 'tx-filter-wallet', { label: wallet.name });

	const row = page.getByRole('row', { name: new RegExp(`${wallet.name}.*145\\.50`) });
	await rowMenuAction(page, row, 'Изменить');

	const dialog = page.getByRole('dialog');
	await fillEditTxAmount(dialog, '199.75');
	await dialog.getByRole('button', { name: 'Сохранить' }).click();
	await expect(dialog).toHaveCount(0, { timeout: 15_000 });
	await expect(page.getByRole('row', { name: /199\.75/ })).toBeVisible({ timeout: 10_000 });
});

test('delete income on /transactions', async ({ page }) => {
	const tag = Date.now();
	const wallet = await createCashWallet(page, `E2E Inc Del ${tag}`);
	await createIncome(page, wallet.id, '167.25', `E2E income delete ${tag}`);

	await page.goto('/transactions');
	await waitAppReady(page);
	await selectCombobox(page, 'tx-filter-wallet', { label: wallet.name });

	const row = page.getByRole('row', { name: new RegExp(`${wallet.name}.*167\\.25`) });
	await rowMenuAction(page, row, 'Удалить');
	await confirmDialog(page);

	await expect(row).toHaveCount(0, { timeout: 10_000 });
});

test('edit expense from dashboard recent list', async ({ page }) => {
	const tag = Date.now();
	const wallet = await createCashWallet(page, `E2E Dash Edit ${tag}`);
	const description = `E2E dash edit ${tag}`;
	await apiJSON(page, 'POST', '/api/v2/transactions', {
		wallet_id: wallet.id,
		type: 'expense',
		amount: '55.40',
		description,
		transaction_date: new Date().toISOString().slice(0, 19).replace('T', ' ')
	});

	await page.goto('/');
	await waitAppReady(page);
	await expandCollapsibleSection(page, 'Последние операции');

	const row = page.getByRole('row', {
		name: new RegExp(`${description}.*55\\.40|55\\.40.*${description}`)
	});
	await rowMenuAction(page, row, 'Изменить');

	const dialog = page.getByRole('dialog');
	await fillEditTxAmount(dialog, '66.80');
	await dialog.getByRole('button', { name: 'Сохранить' }).click();
	await expect(dialog).toHaveCount(0, { timeout: 15_000 });
	await expandCollapsibleSection(page, 'Последние операции');
	await expect(
		page.getByRole('row', {
			name: new RegExp(`${description}.*66\\.80|66\\.80.*${description}`)
		})
	).toBeVisible({ timeout: 10_000 });
});

test('wallet detail desktop: create income', async ({ page }) => {
	const wallet = await createCashWallet(page, `E2E Acc Income ${Date.now()}`);

	await page.setViewportSize({ width: 1280, height: 720 });
	await page.goto(`/wallets/${wallet.id}`);
	await waitAppReady(page);

	await page.getByRole('button', { name: 'Доход', exact: true }).click();
	await fillTransactionForm(page, { amount: '120', wallet: wallet.name });
	await expect(page.getByText('120.00').first()).toBeVisible({ timeout: 10_000 });
});

test('import CSV commits transactions', async ({ page }) => {
	const tag = Date.now();
	const walletName = `E2E Import ${tag}`;
	const description = `E2E import row ${tag}`;
	await createCashWallet(page, walletName);

	const today = new Date();
	const dateStr = `${String(today.getDate()).padStart(2, '0')}.${String(today.getMonth() + 1).padStart(2, '0')}.${today.getFullYear()}`;
	const csv = [
		'Тип,Дата,Сумма списания,Валюта списания,Счет списания,Сумма пополнения,Валюта назначения,Счет пополнения,Категория,Subcategory,Описание,Проект,Пользователь',
		`Расходы,${dateStr},75.00,RUB,${walletName},,,,Продукты,Молоко,${description},,Tester`
	].join('\n');
	const csvPath = path.join(os.tmpdir(), `e2e-import-${tag}.csv`);
	fs.writeFileSync(csvPath, csv, 'utf8');

	try {
		await page.goto('/settings/import');
		await waitAppReady(page);
		await page.locator('input[type="file"]').setInputFiles(csvPath);
		await expect(page.getByText(path.basename(csvPath))).toBeVisible({ timeout: 10_000 });

		await advanceImportToPreview(page);
		await commitImportFromPreview(page);
		await expect(page.getByText(/Создано операций: 1/)).toBeVisible({ timeout: 10_000 });

		const listed = await apiJSON<{ data: unknown[] }>(
			page,
			'GET',
			`/api/v2/transactions?search=${encodeURIComponent(description)}`
		);
		expect(listed.data.length).toBeGreaterThan(0);
	} finally {
		fs.unlinkSync(csvPath);
	}
});

test('login page shows register link when registration enabled', async ({ page }) => {
	await apiJSON(page, 'PUT', '/api/v2/admin/features', {
		registration: true
	});

	const status = await page.request.get('/api/v2/setup/status');
	expect((await status.json()).registration_enabled).toBe(true);

	await page.context().clearCookies();
	await page.goto('/login');
	await waitAppReady(page);
	await expect(page.getByRole('link', { name: 'Зарегистрироваться' })).toBeVisible({
		timeout: 10_000
	});

	await login(page);
	await restoreAdminSession(page);
	await apiJSON(page, 'PUT', '/api/v2/admin/features', {
		registration: false
	});
});
