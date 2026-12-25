import { get } from 'svelte/store';
import { locale } from 'svelte-i18n';
import { cachedGet, invalidateApiCache, seedStaticRef } from '$lib/api/cache';
import { setCurrencyCatalog, type CurrencyInfo } from '$lib/finance';
import { exportCSVUrl } from '$lib/api/export-url';
import { notifySessionExpired, shouldLogoutOnApi401 } from '$lib/auth/session-expired';
import { authHeaders, getAuthServerOrigin, getAuthToken } from '$lib/platform/auth-token';
import {
	clearRefCache,
	fetchWithRefCache,
	isOfflineFetchError,
	OfflineCacheMissError,
	persistCurrenciesCatalog,
	readCategoriesFromOfflineCache,
	readWalletsFromOfflineCache,
	enrichWalletsWithCachedBalances,
	enrichWalletWithCachedBalances,
	readRefCache,
	seedDictionariesFromUIMeta,
	shouldInvalidateRefCacheOnWrite,
	shouldPersistRefCache
} from '$lib/offline/ref-cache';
import {
	findCachedWallet,
	findCachedWalletBalance,
	findCachedCredit,
	findCachedDebt,
	resolveDebtorDetailOffline
} from '$lib/offline/section-fallbacks';
import { indexTransactions } from '$lib/offline/transaction-index';
import { transactionsListPath } from '$lib/api/transactions-path';
import { shouldUseOfflineQueue } from '$lib/offline/network';
import { isServerOfflineMode } from '$lib/offline/server-connectivity';
import { getApiBase } from '$lib/platform/server-url';
import { normalizeServerUrl } from '$lib/platform/server-origin';
import { isNativeApp } from '$lib/platform/native';
import { compressReceiptPhoto } from '$lib/receipt/compress-photo';
import { formDataToNativeMultipart } from '$lib/platform/form-data-native';
import {
	isHttpsOrigin,
	isOriginTrusted,
	nativeHttpRequest,
	nativeResultToApiError
} from '$lib/platform/ssl-trust';
import { abortTimeout } from '$lib/platform/abort-timeout';
import { logApiRequest, logApiResponse } from '$lib/platform/debug-log';

function acceptLanguage(): string {
	const code = get(locale);
	return code === 'en' ? 'en' : 'ru';
}

export type ShareLink = {
	kind: string;
	id: string;
};

export type ApiErrorDetails = {
	links?: ShareLink[];
};

export class ApiError extends Error {
	constructor(
		public code: string,
		message: string,
		public status: number,
		public field?: string,
		public details?: ApiErrorDetails
	) {
		super(message);
		this.name = 'ApiError';
	}
}

/** HTTP statuses that usually mean the server or proxy is temporarily down. */
export function isTransientHttpError(status: number): boolean {
	return status === 408 || status === 502 || status === 503 || status === 504;
}

/** Backup, restore, import and export can outlive the default 12s abort. */
export function isLongRunningApiPath(pathOrUrl: string): boolean {
	return (
		pathOrUrl.includes('/admin/backups/run') ||
		pathOrUrl.includes('/admin/backups/restore') ||
		pathOrUrl.includes('/setup/restore') ||
		pathOrUrl.includes('/import') ||
		pathOrUrl.includes('/export')
	);
}

/** FormData (receipt photo) must outlive the default 12s abort or the client drops a 202 and never polls. */
export function apiAbortTimeoutMs(body: BodyInit | null | undefined, path = ''): number {
	if (isLongRunningApiPath(path)) return 180_000;
	return typeof FormData !== 'undefined' && body instanceof FormData ? 180_000 : 12_000;
}

function shouldLogoutOn401(path: string): boolean {
	return shouldLogoutOnApi401(
		path,
		!!getAuthToken(),
		getAuthServerOrigin(),
		getApiBase(),
		normalizeServerUrl
	);
}

async function fetchApi<T>(
	base: string,
	path: string,
	init?: RequestInit,
	opts?: { auth?: boolean }
): Promise<T> {
	const useAuth = opts?.auth !== false;
	const method = (init?.method ?? 'GET').toUpperCase();
	const headers: Record<string, string> = {
		Accept: 'application/json',
		'Accept-Language': acceptLanguage(),
		...(useAuth ? authHeaders() : {}),
		...(init?.body && !(init.body instanceof FormData)
			? { 'Content-Type': 'application/json' }
			: {}),
		...(init?.headers as Record<string, string> | undefined)
	};

	const startedAt = logApiRequest(base, path, method, headers, init?.body);

	if (isNativeApp() && isHttpsOrigin(base) && isOriginTrusted(base)) {
		const url = `${base}${path}`;
		const multipart =
			init?.body instanceof FormData ? await formDataToNativeMultipart(init.body) : undefined;
		const body =
			multipart !== undefined
				? undefined
				: typeof init?.body === 'string'
					? init.body
					: init?.body && !(init.body instanceof FormData)
						? String(init.body)
						: undefined;
		try {
			const result = await nativeHttpRequest(url, {
				method,
				headers,
				body,
				multipart,
				allowUntrusted: true
			});
			const apiErr = nativeResultToApiError(result);
			if (apiErr) {
				logApiResponse(path, method, startedAt, {
					status: result.status,
					error: apiErr
				});
				throw apiErr;
			}
			// DELETE/logout/etc. return 204 with an empty body — treat as success before JSON checks.
			if (result.status === 204) {
				logApiResponse(path, method, startedAt, { status: 204 });
				return undefined as T;
			}
			if (!result.body) {
				const err = new ApiError('INVALID_RESPONSE', 'Expected JSON from API', result.status ?? 0);
				logApiResponse(path, method, startedAt, { status: result.status, error: err });
				throw err;
			}
			if (!result.ok) {
				let code = 'UNKNOWN';
				let message = 'Request failed';
				let field: string | undefined;
				let details: ApiErrorDetails | undefined;
				try {
					const parsed = JSON.parse(result.body) as {
						error?: { code?: string; message?: string; field?: string };
						details?: ApiErrorDetails;
					};
					code = parsed?.error?.code ?? code;
					message = parsed?.error?.message ?? message;
					field = parsed?.error?.field || undefined;
					details = parsed?.details;
				} catch {
					// ignore
				}
				if ((result.status ?? 0) === 401 && shouldLogoutOn401(path)) {
					notifySessionExpired();
				}
				const err = new ApiError(code, message, result.status ?? 0, field, details);
				logApiResponse(path, method, startedAt, { status: result.status, error: err });
				throw err;
			}
			const parsed = JSON.parse(result.body) as T;
			logApiResponse(path, method, startedAt, { status: result.status, ok: true });
			return parsed;
		} catch (err) {
			if (!(err instanceof ApiError)) {
				logApiResponse(path, method, startedAt, { error: err });
			}
			throw err;
		}
	}

	try {
		const timeoutSignal = abortTimeout(apiAbortTimeoutMs(init?.body, path));
		const res = await fetch(`${base}${path}`, {
			credentials: 'omit',
			headers: {
				Accept: 'application/json',
				'Accept-Language': acceptLanguage(),
				...(useAuth ? authHeaders() : {}),
				...(init?.body && !(init.body instanceof FormData)
					? { 'Content-Type': 'application/json' }
					: {}),
				...init?.headers
			},
			...init,
			signal: init?.signal ?? timeoutSignal
		});

		if (!res.ok) {
			let code = 'UNKNOWN';
			let message = res.statusText;
			let field: string | undefined;
			let details: ApiErrorDetails | undefined;
			try {
				const body = await res.json();
				code = body?.error?.code ?? code;
				message = body?.error?.message ?? message;
				field = body?.error?.field || undefined;
				details = body?.details;
			} catch {
				// ignore
			}
			if (res.status === 401 && shouldLogoutOn401(path)) {
				notifySessionExpired();
			}
			const err = new ApiError(code, message, res.status, field, details);
			logApiResponse(path, method, startedAt, { status: res.status, error: err });
			throw err;
		}

		if (res.status === 204) {
			logApiResponse(path, method, startedAt, { status: 204 });
			return undefined as T;
		}
		const contentType = res.headers.get('content-type') ?? '';
		if (!contentType.includes('json')) {
			const err = new ApiError('INVALID_RESPONSE', 'Expected JSON from API', res.status);
			logApiResponse(path, method, startedAt, { status: res.status, error: err });
			throw err;
		}
		const json = (await res.json()) as T;
		logApiResponse(path, method, startedAt, { status: res.status, ok: true });
		return json;
	} catch (err) {
		if (!(err instanceof ApiError)) {
			logApiResponse(path, method, startedAt, { error: err });
		}
		throw err;
	}
}

async function request<T>(path: string, init?: RequestInit, opts?: { auth?: boolean }): Promise<T> {
	const base = getApiBase();
	if (!base) {
		throw new ApiError('NO_SERVER', 'Server URL is not configured', 0);
	}
	const method = (init?.method ?? 'GET').toUpperCase();
	const fetcher = () => fetchApi<T>(base, path, init, opts);
	if (method === 'GET' && shouldUseOfflineQueue()) {
		if (shouldPersistRefCache(path)) {
			return fetchWithRefCache(path, fetcher);
		}
		// Non-cacheable GETs (setup/status, preview, …) must fail fast offline.
		if (isServerOfflineMode()) {
			throw new OfflineCacheMissError(path);
		}
	}
	const result = await fetcher();
	if (method !== 'GET' && shouldInvalidateRefCacheOnWrite(path)) {
		// Keep persistable GET snapshots (offline sections stay open). Next online
		// GET hits the network. Dictionaries + wallets still seed from ui/meta if empty.
		invalidateApiCache();
		if (path.split('?')[0] === '/api/v2/user/data') {
			clearRefCache();
		} else {
			clearRefCache({ preserveAuthMe: true });
		}
	}
	return result;
}

/** Health check against arbitrary origin (before URL is saved). */
export function pingServer(origin: string) {
	return fetchApi<{ status: string; version: string; db: string }>(
		origin,
		'/api/v2/health',
		undefined,
		{ auth: false }
	);
}

export type RestoreJob = {
	id: string;
	status: 'queued' | 'running' | 'done' | 'failed';
	source: 'admin' | 'setup';
	filename?: string;
	configured?: boolean;
	error_message?: string;
	created_at: string;
	started_at?: string;
	finished_at?: string;
};

export type SetupStatus = {
	configured: boolean;
	database: string;
	registration_enabled: boolean;
	external_url: string;
	user_data_empty?: boolean;
	v1_import_candidates?: { filename: string }[];
	restore_running?: boolean;
	restore_job?: RestoreJob;
};

export type SetupPayload = {
	admin_login: string;
	admin_display_name: string;
	admin_password: string;
	admin_password_confirm: string;
	registration_enabled: boolean;
	external_url: string;
};

export type SetupRestoreResponse = RestoreJob;

export type VersionCheckResult = {
	current_version: string;
	latest_version?: string;
	update_available: boolean;
	release_url?: string;
};

export type UserStatus = 'active' | 'pending' | 'banned';

export type User = {
	id: string;
	login: string;
	display_name: string;
	is_admin: boolean;
	status: UserStatus;
	language: string;
	currency: string;
	timezone: string;
	theme: string;
};

export type UserSettings = {
	display_name: string;
	language: string;
	currency: string;
	timezone: string;
	theme: string;
};

export type NotificationTemplate = {
	trigger_type: string;
	template: string;
	placeholders: string[];
	is_custom: boolean;
};

export type NotificationSettings = {
	secret_key_configured: boolean;
	telegram_enabled: boolean;
	telegram_configured: boolean;
	telegram_chat_id?: string | null;
	max_enabled: boolean;
	max_configured: boolean;
	max_provider?: 'a161' | 'official' | null;
	max_user_id?: number | null;
	max_recipient_id?: number | null;
	trigger_debt: boolean;
	trigger_credit: boolean;
	trigger_subscription?: boolean;
	trigger_planned: boolean;
	trigger_negative_balance: boolean;
	trigger_budget: boolean;
	trigger_auto_topup_disabled: boolean;
	trigger_password_reset?: boolean;
	trigger_user_registration?: boolean;
	debt_days_before: number;
	my_debt_overdue_days_limit: number;
	owed_debt_overdue_start_after_days: number;
	owed_debt_overdue_days_limit: number;
	credit_days_before: number;
	subscription_days_before?: number;
	notification_time_local: string;
	templates: NotificationTemplate[];
};

export type NotificationSettingsUpdate = {
	telegram_enabled?: boolean;
	telegram_bot_token?: string;
	telegram_chat_id?: string;
	max_enabled?: boolean;
	max_provider?: 'a161' | 'official';
	max_token?: string;
	max_user_id?: number | null;
	max_recipient_id?: number | null;
	trigger_debt?: boolean;
	trigger_credit?: boolean;
	trigger_subscription?: boolean;
	trigger_planned?: boolean;
	trigger_negative_balance?: boolean;
	trigger_budget?: boolean;
	trigger_auto_topup_disabled?: boolean;
	trigger_password_reset?: boolean;
	trigger_user_registration?: boolean;
	debt_days_before?: number;
	my_debt_overdue_days_limit?: number;
	owed_debt_overdue_start_after_days?: number;
	owed_debt_overdue_days_limit?: number;
	credit_days_before?: number;
	subscription_days_before?: number;
	notification_time_local?: string;
	templates?: Array<{ trigger_type: string; template: string }>;
};

export type NotificationInterceptBankBinding = {
	package_name: string;
	bank_id: string;
	wallet_id: string;
};

export type NotificationInterceptCardBinding = {
	bank_id: string;
	last4: string;
	wallet_id: string;
};

export type NotificationInterceptBindings = {
	bank_bindings: NotificationInterceptBankBinding[];
	card_bindings: NotificationInterceptCardBinding[];
};

export type AdminSettings = {
	external_url: string;
	secret_key_set: boolean;
};

export type AdminSettingsUpdate = {
	external_url: string;
};

export type FeaturesSnapshot = Record<string, boolean>;

export type AdminDiagnostics = {
	app_version: string;
	build_commit: string;
	build_time: string;
	db_migration_version: number;
	install_method: string;
	previous_app_version: string | null;
	go_version: string;
	os: string;
	arch: string;
	uptime_seconds: number;
	db_size_bytes: number;
	users_count: number;
	data_dir: string;
	log_dir: string;
	addr: string;
	static_embed: boolean;
	external_url: string;
	env: Record<string, string>;
};

export type APIToken = {
	id: string;
	name: string;
	token_prefix: string;
	expires_at: string | null;
	last_used_at: string | null;
	created_at: string;
};

export type APITokenCreated = APIToken & {
	token: string;
	never_expires?: boolean;
};

export type BackupFile = {
	filename: string;
	size: number;
	created_at: string;
};

export type BackupSettings = {
	backup_enabled: boolean;
	backup_time: string;
	backup_retention: number;
};

export function getSetupStatus() {
	return request<SetupStatus>('/api/v2/setup/status');
}

export function getVersionCheck() {
	return request<VersionCheckResult>('/api/v2/version/check');
}

export function postSetup(payload: SetupPayload) {
	return request<{ message: string }>('/api/v2/setup', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function postSetupRestore(file: File, confirm: string = 'RESTORE') {
	const form = new FormData();
	form.append('file', file);
	form.append('confirm', confirm);
	return request<SetupRestoreResponse>('/api/v2/setup/restore', {
		method: 'POST',
		body: form
	});
}

export function getHealth() {
	return request<{ status: string; version: string; db: string }>('/api/v2/health');
}

export function login(login: string, password: string) {
	return request<{ token: string; user: User }>(
		'/api/v2/auth/login',
		{
			method: 'POST',
			body: JSON.stringify({ login, password })
		},
		{ auth: false }
	);
}

export function register(
	login: string,
	password: string,
	passwordConfirm: string,
	displayName: string
) {
	return request<{ user: User }>('/api/v2/auth/register', {
		method: 'POST',
		body: JSON.stringify({
			login,
			password,
			password_confirm: passwordConfirm,
			display_name: displayName
		})
	});
}

export function logout() {
	invalidateApiCache();
	return request<void>('/api/v2/auth/logout', { method: 'POST' });
}

export type PasswordResetRequest = {
	id: string;
	user_id: string;
	login: string;
	display_name: string;
	created_at: string;
};

export function requestPasswordReset(login: string) {
	return request<void>(
		'/api/v2/auth/request-password-reset',
		{
			method: 'POST',
			body: JSON.stringify({ login })
		},
		{ auth: false }
	);
}

export function listPasswordResetRequests() {
	return request<PasswordResetRequest[]>('/api/v2/admin/password-reset-requests');
}

export function ackPasswordResetRequest(id: string) {
	return request<void>(`/api/v2/admin/password-reset-requests/${id}/ack`, { method: 'POST' });
}

export function getMe() {
	return request<User>('/api/v2/auth/me', { signal: abortTimeout(8_000) });
}

export function getUserSettings() {
	return request<UserSettings>('/api/v2/user/settings');
}

export function putUserSettings(settings: UserSettings) {
	return request<UserSettings>('/api/v2/user/settings', {
		method: 'PUT',
		body: JSON.stringify(settings)
	});
}

export function deleteUserData() {
	return request<void>('/api/v2/user/data', { method: 'DELETE' });
}

export function getNotificationSettings() {
	return request<NotificationSettings>('/api/v2/user/notifications');
}

export function putNotificationSettings(payload: NotificationSettingsUpdate) {
	return request<NotificationSettings>('/api/v2/user/notifications', {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function getNotificationInterceptBindings() {
	return request<NotificationInterceptBindings>('/api/v2/user/notification-intercept/bindings');
}

export function putNotificationInterceptBindings(payload: NotificationInterceptBindings) {
	return request<NotificationInterceptBindings>('/api/v2/user/notification-intercept/bindings', {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function sendNotificationTest(channel: 'telegram' | 'max') {
	return request<{ status: string }>('/api/v2/user/notifications/test', {
		method: 'POST',
		body: JSON.stringify({ channel })
	});
}

export function previewNotificationTemplate(payload: { trigger_type: string; template: string }) {
	return request<{ text: string }>('/api/v2/user/notifications/templates/preview', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function resetNotificationTemplates(triggerType?: string) {
	return request<NotificationSettings>('/api/v2/user/notifications/templates/reset', {
		method: 'POST',
		body: JSON.stringify(triggerType ? { trigger_type: triggerType } : {})
	});
}

export function changePassword(
	currentPassword: string,
	newPassword: string,
	newPasswordConfirm: string
) {
	return request<void>('/api/v2/user/password', {
		method: 'PUT',
		body: JSON.stringify({
			current_password: currentPassword,
			new_password: newPassword,
			new_password_confirm: newPasswordConfirm
		})
	});
}

export function listTokens() {
	return request<APIToken[]>('/api/v2/user/tokens');
}

export function createToken(
	name: string,
	opts?: { neverExpires?: boolean; expiresAt?: string | null }
) {
	const body: { name: string; never_expires?: boolean; expires_at?: string | null } = { name };
	if (opts?.neverExpires) {
		body.never_expires = true;
	} else if (opts?.expiresAt) {
		body.expires_at = opts.expiresAt;
	}
	return request<APITokenCreated>('/api/v2/user/tokens', {
		method: 'POST',
		body: JSON.stringify(body)
	});
}

export function deleteToken(id: string) {
	return request<void>(`/api/v2/user/tokens/${id}`, { method: 'DELETE' });
}

export function getAdminSettings() {
	return request<AdminSettings>('/api/v2/admin/settings');
}

export function putAdminSettings(settings: AdminSettingsUpdate) {
	return request<AdminSettings>('/api/v2/admin/settings', {
		method: 'PUT',
		body: JSON.stringify(settings)
	});
}

export function putAdminNotificationSecretKey(notificationSecretKey: string) {
	return request<AdminSettings>('/api/v2/admin/settings/notification-secret', {
		method: 'PUT',
		body: JSON.stringify({ notification_secret_key: notificationSecretKey })
	});
}

export function getFeatures() {
	return request<FeaturesSnapshot>('/api/v2/features');
}

export type FamilyKind = 'family' | 'team';

export type Family = {
	id: string;
	name: string;
	kind: FamilyKind;
	created_at: string;
};

export type FamilyMember = {
	user_id: string;
	display_name: string;
	login: string;
	role: 'owner' | 'member';
	joined_at: string;
};

export type FamilyMe = {
	family: Family | null;
	role?: 'owner' | 'member';
	members?: FamilyMember[];
};

export type FamilyInvite = {
	id: string;
	code: string;
	url?: string;
	created_at?: string;
	expires_at: string;
};

export type FamilyInvitePreview = {
	family_name: string;
	owner_display_name: string;
	expires_at: string;
};

export function getFamilyMe() {
	return request<FamilyMe>('/api/v2/family/me');
}

export function createFamily(opts?: { name?: string; kind?: FamilyKind }) {
	const body: { name?: string; kind?: FamilyKind } = {};
	if (opts?.name) body.name = opts.name;
	if (opts?.kind) body.kind = opts.kind;
	return request<FamilyMe>('/api/v2/family', {
		method: 'POST',
		body: JSON.stringify(body)
	});
}

export function renameFamily(name: string) {
	return request<FamilyMe>('/api/v2/family/me', {
		method: 'PATCH',
		body: JSON.stringify({ name })
	});
}

export function listFamilyInvites() {
	return request<FamilyInvite[]>('/api/v2/family/me/invites');
}

export function createFamilyInvite() {
	return request<FamilyInvite>('/api/v2/family/me/invites', { method: 'POST' });
}

export function revokeFamilyInvite(id: string) {
	return request<void>(`/api/v2/family/me/invites/${encodeURIComponent(id)}`, {
		method: 'DELETE'
	});
}

export function previewFamilyInvite(code: string) {
	return request<FamilyInvitePreview>('/api/v2/family-invites/preview', {
		method: 'POST',
		body: JSON.stringify({ code })
	});
}

export function acceptFamilyInvite(code: string) {
	return request<FamilyMe>('/api/v2/family-invites/accept', {
		method: 'POST',
		body: JSON.stringify({ code })
	});
}

export function leaveFamily() {
	return request<void>('/api/v2/family/me/leave', { method: 'POST' });
}

export function kickFamilyMember(userId: string) {
	return request<void>(`/api/v2/family/me/members/${encodeURIComponent(userId)}`, {
		method: 'DELETE'
	});
}

export function transferFamily(userId: string) {
	return request<FamilyMe>('/api/v2/family/me/transfer', {
		method: 'POST',
		body: JSON.stringify({ user_id: userId })
	});
}

export function dissolveFamily(confirmMembers = false) {
	return request<void>('/api/v2/family/me/dissolve', {
		method: 'POST',
		body: JSON.stringify({ confirm_members: confirmMembers })
	});
}

export function getAdminDiagnostics() {
	return request<AdminDiagnostics>('/api/v2/admin/diagnostics');
}

export function listBackups() {
	return request<BackupFile[]>('/api/v2/admin/backups');
}

export function getBackupSettings() {
	return request<BackupSettings>('/api/v2/admin/backups/settings');
}

export function putBackupSettings(settings: BackupSettings) {
	return request<BackupSettings>('/api/v2/admin/backups/settings', {
		method: 'PUT',
		body: JSON.stringify(settings)
	});
}

export type BackupJob = {
	id: string;
	status: 'queued' | 'running' | 'done' | 'failed';
	filename?: string;
	error_message?: string;
	created_at: string;
	started_at?: string;
	finished_at?: string;
};

export function runBackup() {
	return request<BackupJob>('/api/v2/admin/backups/run', { method: 'POST' });
}

export function getBackupJob(id: string) {
	return request<BackupJob>(`/api/v2/admin/backups/jobs/${encodeURIComponent(id)}`);
}

export function getCurrentBackupJob() {
	return request<BackupJob | undefined>('/api/v2/admin/backups/jobs/current');
}

export async function waitForBackupJob(id: string, timeoutMs = 600_000): Promise<BackupJob> {
	const deadline = Date.now() + timeoutMs;
	for (;;) {
		const job = await getBackupJob(id);
		if (job.status === 'done' || job.status === 'failed') {
			return job;
		}
		if (Date.now() >= deadline) {
			throw new Error('backup job timeout');
		}
		await new Promise((resolve) => setTimeout(resolve, 500));
	}
}

export function restoreBackup(file: File, confirm: string) {
	const form = new FormData();
	form.append('file', file);
	form.append('confirm', confirm);
	return request<RestoreJob>('/api/v2/admin/backups/restore', {
		method: 'POST',
		body: form
	});
}

export function getCurrentRestoreJob() {
	return request<RestoreJob | undefined>('/api/v2/restore/jobs/current');
}

export function getRestoreJob(id: string) {
	return request<RestoreJob>(`/api/v2/restore/jobs/${encodeURIComponent(id)}`);
}

export function backupDownloadUrl(filename?: string) {
	if (filename) {
		return `/api/v2/admin/backups/${encodeURIComponent(filename)}/download`;
	}
	return '/api/v2/admin/backups/download';
}

export async function getRegistrationEnabled(): Promise<boolean> {
	try {
		const s = await getSetupStatus();
		return s.registration_enabled;
	} catch {
		return false;
	}
}

export type Bank = {
	id: string;
	name: string;
	bic: string | null;
	icon_path: string;
	sort_order: number;
};

export type WalletType = 'cash' | 'bank' | 'credit_card' | 'deposit';

export type CatalogScope = 'all' | 'personal' | 'family';

export type PersonRef = {
	user_id: string;
	display_name: string;
};

export type Wallet = {
	id: string;
	name: string;
	type: WalletType;
	scope?: 'personal' | 'family';
	original_owner?: PersonRef | null;
	bank_id: string | null;
	bank_name?: string | null;
	bank_icon?: string | null;
	initial_balance: number;
	balance: number;
	balance_display: string;
	credit_limit?: number | null;
	credit_limit_display?: string | null;
	payment_wallet_id?: string | null;
	auto_topup_enabled?: boolean;
	auto_topup_threshold?: number | null;
	auto_topup_threshold_display?: string | null;
	auto_topup_target?: number | null;
	auto_topup_target_display?: string | null;
	auto_topup_source_wallet_id?: string | null;
	status: 'active' | 'archived' | 'deleted';
	is_primary: boolean;
	currency?: string;
	created_at: string;
	updated_at: string;
	deposit?: {
		opened_on: string;
		target_amount?: number | null;
		target_date?: string | null;
		interest_rate?: number | null;
		interest_period?: string | null;
		interest_anchor?: string | null;
		interest_time_local?: string | null;
		alert_at_percent?: number | null;
		progress_percent?: number | null;
		remaining?: number | null;
		remaining_display?: string | null;
		interest_received?: number;
		accrued_ranges?: { from: string; to: string }[];
	} | null;
};

export type Category = {
	id: string;
	name: string;
	type: 'income' | 'expense';
	icon: string;
	sort_order: number;
	is_primary: boolean;
	is_system: boolean;
	subcategory_count: number;
	scope?: 'personal' | 'family';
	created_at: string;
};

export type Subcategory = {
	id: string;
	category_id: string;
	name: string;
	icon: string;
	sort_order: number;
	scope?: 'personal' | 'family';
	created_at: string;
};

export function listBanks() {
	return cachedGet('/api/v2/banks', () => request<Bank[]>('/api/v2/banks'));
}

export type Currency = CurrencyInfo;

export function listCurrencies() {
	return cachedGet('/api/v2/currencies', () => request<Currency[]>('/api/v2/currencies')).then(
		(rows) => {
			setCurrencyCatalog(rows);
			persistCurrenciesCatalog(rows);
			return rows;
		}
	);
}

export type UIMetaWalletRef = {
	id: string;
	name: string;
	type: WalletType;
	status: 'active' | 'archived' | 'deleted';
	bank_id?: string;
	currency?: string;
	scope?: 'personal' | 'family';
};

export type UIMeta = {
	wallets: UIMetaWalletRef[];
	banks: Bank[];
	expense_categories: Category[];
	income_categories: Category[];
	debtors: Debtor[];
	shops: Shop[];
	tags: Tag[];
	transaction_templates?: TransactionTemplate[];
	active_credits: Credit[];
	closed_credits: Credit[];
};

export type UIi18nCatalog = {
	version: string;
	lang: string;
	messages: Record<string, string>;
};

async function warmSubcategoriesCache(categories: Category[]): Promise<void> {
	const withSubs = categories.filter((c) => c.subcategory_count > 0);
	const missing = withSubs.filter(
		(c) => readRefCache<unknown[]>(`/api/v2/categories/${c.id}/subcategories`) === null
	);
	if (!missing.length) return;
	const concurrency = 4;
	let index = 0;
	async function worker() {
		while (index < missing.length) {
			const cat = missing[index++];
			try {
				await listSubcategories(cat.id);
			} catch {
				// best-effort cache warm
			}
		}
	}
	await Promise.all(Array.from({ length: Math.min(concurrency, missing.length) }, () => worker()));
}

/** Prefetch subcategory lists — manual sync / deferred warm only (not on every getUIMeta). */
export async function warmAllSubcategoriesCache(): Promise<void> {
	const meta = readRefCache<UIMeta>('/api/v2/ui/meta');
	if (!meta) return;
	await warmSubcategoriesCache([...meta.expense_categories, ...meta.income_categories]);
}

export async function getUIMeta() {
	const meta = await request<UIMeta>('/api/v2/ui/meta');
	seedStaticRef('/api/v2/banks', meta.banks);
	seedStaticRef('/api/v2/shops', meta.shops ?? []);
	seedStaticRef('/api/v2/tags', meta.tags ?? []);
	seedStaticRef('/api/v2/transaction-templates', meta.transaction_templates ?? []);
	seedDictionariesFromUIMeta(meta);
	return meta;
}

/** UI string catalog for remote i18n sync when APK is behind the server. */
export function getUIi18n(lang: string) {
	const code = lang === 'en' ? 'en' : 'ru';
	return request<UIi18nCatalog>(`/api/v2/ui/i18n/${code}`);
}

export function listWallets(status?: 'active' | 'archived' | 'deleted') {
	const q = status ? `?status=${status}` : '';
	const path = `/api/v2/wallets${q}`;
	const finalize = (rows: Wallet[]) => enrichWalletsWithCachedBalances(rows);
	return request<Wallet[]>(path)
		.then((rows) => {
			if (rows.length > 0 || !isServerOfflineMode()) return finalize(rows);
			return finalize(readWalletsFromOfflineCache(status) ?? rows);
		})
		.catch((err) => {
			if (!isOfflineFetchError(err)) throw err;
			const fromCache = readWalletsFromOfflineCache(status);
			if (fromCache !== null) return fromCache;
			throw err;
		});
}

export function getWallet(id: string) {
	return request<Wallet>(`/api/v2/wallets/${id}`)
		.then(enrichWalletWithCachedBalances)
		.catch((err) => {
			if (!isOfflineFetchError(err)) throw err;
			const found = findCachedWallet(id);
			if (found) return enrichWalletWithCachedBalances(found);
			throw err;
		});
}

export function createWallet(payload: {
	name: string;
	type: WalletType;
	bank_id?: string;
	initial_balance: string;
	credit_limit?: string;
	payment_wallet_id?: string;
	currency?: string;
	shared?: boolean;
	opened_on?: string;
	target_amount?: string;
	target_date?: string;
	interest_rate?: number;
	interest_period?: string;
	interest_anchor?: string;
	interest_time_local?: string;
	alert_at_percent?: number;
}) {
	return request<Wallet>('/api/v2/wallets', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateWallet(
	id: string,
	payload: {
		name: string;
		bank_id?: string;
		initial_balance?: string;
		credit_limit?: string;
		payment_wallet_id?: string | null;
		auto_topup_enabled?: boolean;
		auto_topup_threshold?: string;
		auto_topup_target?: string;
		auto_topup_source_wallet_id?: string;
		opened_on?: string;
		target_amount?: string;
		target_date?: string;
		interest_rate?: number;
		interest_period?: string;
		interest_anchor?: string;
		interest_time_local?: string;
		alert_at_percent?: number;
		rate_effective_from?: string;
		clear_target?: boolean;
	}
) {
	return request<Wallet>(`/api/v2/wallets/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function previewDepositInterest(id: string, from: string, to: string) {
	return request<{
		amount: number;
		calculated_amount: number;
		period_from: string;
		period_to: string;
	}>(`/api/v2/wallets/${id}/interest/preview`, {
		method: 'POST',
		body: JSON.stringify({ from, to })
	});
}

export function getDepositRateHistory(id: string) {
	return request<
		{
			interest_rate: number;
			interest_period: string;
			interest_anchor?: string | null;
			effective_from: string;
		}[]
	>(`/api/v2/wallets/${id}/rate-history`);
}

export function postDepositInterest(id: string, from: string, to: string, amount?: string) {
	return request<{ amount: number; calculated_amount: number; transaction_id: string }>(
		`/api/v2/wallets/${id}/interest`,
		{ method: 'POST', body: JSON.stringify({ from, to, amount }) }
	);
}

export function changeWalletCreditLimit(id: string, creditLimit: string) {
	return request<Wallet>(`/api/v2/wallets/${id}/credit-limit`, {
		method: 'PUT',
		body: JSON.stringify({ credit_limit: creditLimit })
	});
}

export type MovedCounts = {
	transactions: number;
	credits: number;
	subscriptions: number;
	recurring: number;
	budgets: number;
	debts: number;
	templates: number;
};

export type ShareWalletResult = Wallet & {
	details?: { moved?: MovedCounts };
};

export function shareWallet(id: string) {
	return request<ShareWalletResult>(`/api/v2/wallets/${encodeURIComponent(id)}/share`, {
		method: 'POST'
	});
}

export function unshareWallet(id: string) {
	return request<ShareWalletResult>(`/api/v2/wallets/${encodeURIComponent(id)}/unshare`, {
		method: 'POST'
	});
}

export function archiveWallet(id: string, transferToWalletId?: string) {
	const q = transferToWalletId
		? `?transfer_to_wallet_id=${encodeURIComponent(transferToWalletId)}`
		: '';
	return request<Wallet>(`/api/v2/wallets/${id}/archive${q}`, { method: 'POST' });
}

export function unarchiveWallet(id: string) {
	return request<Wallet>(`/api/v2/wallets/${id}/unarchive`, { method: 'POST' });
}

export function setPrimaryWallet(id: string) {
	return request<Wallet>(`/api/v2/wallets/${id}/primary`, { method: 'POST' });
}

export function deleteWallet(id: string, transferToWalletId?: string) {
	const q = transferToWalletId
		? `?transfer_to_wallet_id=${encodeURIComponent(transferToWalletId)}`
		: '';
	return request<void>(`/api/v2/wallets/${id}${q}`, { method: 'DELETE' });
}

export function listCategories(type?: 'income' | 'expense', scope?: CatalogScope) {
	const qs = new URLSearchParams();
	if (type) qs.set('type', type);
	if (scope && scope !== 'all') qs.set('scope', scope);
	const q = qs.toString();
	const path = `/api/v2/categories${q ? `?${q}` : ''}`;
	return request<Category[]>(path)
		.then((rows) => {
			if (rows.length > 0 || !isServerOfflineMode()) return rows;
			return readCategoriesFromOfflineCache<Category>(type) ?? rows;
		})
		.catch((err) => {
			if (!isOfflineFetchError(err)) throw err;
			return readCategoriesFromOfflineCache<Category>(type) ?? [];
		});
}

export function createCategory(payload: {
	name: string;
	type: 'income' | 'expense';
	icon: string;
	sort_order?: number;
	scope?: 'personal' | 'family';
}) {
	return request<Category>('/api/v2/categories', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateCategory(
	id: string,
	payload: { name: string; icon: string; sort_order?: number }
) {
	return request<Category>(`/api/v2/categories/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function deleteCategory(id: string) {
	return request<void>(`/api/v2/categories/${id}`, { method: 'DELETE' });
}

export function reorderCategories(type: 'income' | 'expense', ids: string[]) {
	return request<Category[]>('/api/v2/categories/order', {
		method: 'PUT',
		body: JSON.stringify({ type, ids })
	});
}

export function setPrimaryCategory(id: string) {
	return request<Category>(`/api/v2/categories/${id}/primary`, { method: 'POST' });
}

export function listSubcategories(categoryId: string) {
	return request<Subcategory[]>(`/api/v2/categories/${categoryId}/subcategories`).catch((err) => {
		if (!isOfflineFetchError(err)) throw err;
		return [];
	});
}

export function reorderSubcategories(categoryId: string, ids: string[]) {
	return request<Subcategory[]>(`/api/v2/categories/${categoryId}/subcategories/order`, {
		method: 'PUT',
		body: JSON.stringify({ ids })
	});
}

export function createSubcategory(categoryId: string, payload: { name: string; icon?: string }) {
	return request<Subcategory>(`/api/v2/categories/${categoryId}/subcategories`, {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateSubcategory(id: string, payload: { name: string; icon?: string }) {
	return request<Subcategory>(`/api/v2/subcategories/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function deleteSubcategory(id: string) {
	return request<void>(`/api/v2/subcategories/${id}`, { method: 'DELETE' });
}

export type Transaction = {
	id: string;
	scope?: 'personal' | 'family';
	created_by?: PersonRef | null;
	wallet_id: string;
	wallet_name?: string;
	wallet_status?: 'active' | 'archived' | 'deleted';
	transfer_wallet_name?: string;
	transfer_wallet_status?: 'active' | 'archived' | 'deleted';
	transfer_wallet_masked?: boolean;
	transfer_wallet_label?: string;
	currency?: string;
	type: 'income' | 'expense' | 'transfer';
	kind: 'manual' | 'future';
	amount: number;
	amount_display: string;
	commission?: number;
	commission_display?: string;
	description: string | null;
	shop_id?: string | null;
	shop_name?: string | null;
	shop_icon?: string | null;
	tags?: TagRef[];
	category_id: string | null;
	category_name?: string | null;
	category_icon?: string | null;
	category_is_system?: boolean;
	subcategory_id: string | null;
	subcategory_name?: string | null;
	subcategory_icon?: string | null;
	deletable?: boolean;
	transfer_group_id?: string | null;
	transfer_wallet_id?: string | null;
	transfer_is_out?: boolean;
	credit_payment_linked?: boolean;
	interest_accrual?: boolean;
	interest_period_from?: string;
	interest_period_to?: string;
	interest_calculated_amount?: number;
	subscription_id?: string | null;
	receipt_import_id?: string | null;
	store_id?: string | null;
	store_name?: string | null;
	transaction_date: string;
	created_at: string;
	updated_at: string;
};

export type RecurringOperation = {
	id: string;
	type: 'income' | 'expense';
	amount: number;
	amount_display: string;
	description: string | null;
	wallet_id: string;
	wallet_name: string;
	category_id: string;
	category_name: string;
	subcategory_id: string | null;
	subcategory_name: string | null;
	period: 'week' | 'two_weeks' | 'month' | 'year';
	weekday: number | null;
	day_of_month: number | null;
	start_date: string;
	time_local: string;
	next_run_at: string;
	last_run_at: string | null;
	active: boolean;
	created_at: string;
	updated_at: string;
};

export type TransactionList = {
	data: Transaction[];
	meta: { page: number; limit: number; total: number };
};

export type StatsSummary = {
	income_total: number;
	expense_total: number;
	transaction_count: number;
	currency?: string;
	available_currencies?: string[];
};

export type StatsCategoryItem = {
	category_id: string;
	category_name: string;
	icon: string;
	type: 'income' | 'expense';
	total: number;
	percentage: number;
	count: number;
};

export type StatsSubcategoryItem = {
	category_id: string;
	category_name: string;
	category_icon: string;
	subcategory_id: string;
	subcategory_name: string;
	total: number;
	percentage: number;
	count: number;
};

export type StatsPeriodItem = {
	period: string;
	income: number;
	expense: number;
};

export type StatsNetWorthSnapshot = {
	period?: string;
	as_of: string;
	net_worth: number;
	net_worth_display: string;
	assets: number;
	assets_display: string;
	liabilities: number;
	liabilities_display: string;
	cash_bank: number;
	cash_bank_display: string;
	deposits?: number;
	deposits_display?: string;
	owed_to_me: number;
	owed_to_me_display: string;
	i_owe: number;
	i_owe_display: string;
	credits_remaining: number;
	credits_remaining_display: string;
	credit_cards_debt: number;
	credit_cards_debt_display: string;
};

export type StatsNetWorthResponse = {
	current: StatsNetWorthSnapshot;
	items: StatsNetWorthSnapshot[];
	currency?: string;
	available_currencies?: string[];
};

export type StatsContext = StatsSummary & {
	scope: 'all' | 'wallet' | 'debtor' | 'credit' | 'debts';
	scope_id?: string;
	lent_total?: number;
	borrowed_total?: number;
	paid_total?: number;
	payment_count?: number;
	remaining_amount?: number;
};

export type WalletBalanceSummary = {
	id: string;
	name: string;
	type: WalletType;
	scope?: 'personal' | 'family';
	currency?: string;
	bank_icon?: string | null;
	balance: number;
	balance_display: string;
	forecast_balance: number;
	forecast_display: string;
	has_future_this_month: boolean;
	has_planned_this_month?: boolean;
	has_subscriptions_this_month?: boolean;
	is_primary: boolean;
	credit_limit?: number | null;
	credit_limit_display?: string | null;
	auto_topup_enabled?: boolean;
	auto_topup_threshold?: number | null;
	auto_topup_threshold_display?: string | null;
	auto_topup_target?: number | null;
	auto_topup_target_display?: string | null;
	auto_topup_source_wallet_id?: string | null;
	deposit?: Wallet['deposit'];
};

export type CreditCardsSummary = {
	total_balance: number;
	total_forecast: number;
	total_limit: number;
	count: number;
	total_balance_display: string;
	total_forecast_display: string;
	total_limit_display: string;
};

export type TotalsByCurrency = {
	currency: string;
	total_balance: number;
	total_forecast: number;
	total_balance_display: string;
	total_forecast_display: string;
};

export type CreditCardsByCurrency = CreditCardsSummary & { currency: string };

export type WalletsSummary = {
	wallets: WalletBalanceSummary[];
	total_balance: number;
	total_forecast: number;
	totals_by_currency?: TotalsByCurrency[];
	credit_cards_summary?: CreditCardsSummary | null;
	credit_cards_by_currency?: CreditCardsByCurrency[];
	deposits_summary?: {
		total_balance: number;
		total_forecast: number;
		count: number;
		total_balance_display: string;
		total_forecast_display: string;
	} | null;
};

export type Dashboard = {
	total_balance: number;
	total_forecast: number;
	totals_by_currency?: TotalsByCurrency[];
	inbox_count?: number;
	credit_cards_summary?: CreditCardsSummary | null;
	credit_cards_by_currency?: CreditCardsByCurrency[];
	deposits_summary?: {
		total_balance: number;
		total_forecast: number;
		count: number;
		total_balance_display: string;
		total_forecast_display: string;
	} | null;
	wallets: WalletBalanceSummary[];
	recent_transactions: Transaction[];
	debts_summary: DebtsSummary;
};

export type CategoryRuleKind = 'category_wallet' | 'text_category';

export type CategoryRule = {
	id: string;
	kind: CategoryRuleKind;
	pattern?: string | null;
	category_id: string;
	subcategory_id?: string | null;
	default_wallet_id?: string | null;
	priority: number;
	created_at: string;
	updated_at: string;
};

export type CategoryRuleUpsert = {
	kind: CategoryRuleKind;
	pattern?: string | null;
	category_id: string;
	subcategory_id?: string | null;
	default_wallet_id?: string | null;
};

export type CategoryRuleTextMatch = {
	rule_id: string;
	pattern: string;
	category_id: string;
	subcategory_id?: string | null;
	priority: number;
};

export type CategoryRuleEvaluateResult = {
	text_matches: CategoryRuleTextMatch[];
	wallet_suggestion: { rule_id: string; wallet_id: string } | null;
	ambiguous: boolean;
};

export type DebtsSummaryByCurrency = {
	currency: string;
	i_owe: number;
	owed_to_me: number;
	overdue_i_owe: number;
	overdue_owed_to_me: number;
	active_count: number;
};

export type DebtsSummary = {
	i_owe: number;
	owed_to_me: number;
	overdue_i_owe: number;
	overdue_owed_to_me: number;
	active_count: number;
	by_currency?: DebtsSummaryByCurrency[];
};

export type DebtTransaction = {
	id: string;
	wallet_id: string;
	wallet_name?: string;
	type: string;
	kind: string;
	amount: number;
	amount_display: string;
	description: string | null;
	category_name?: string;
	transaction_date: string;
	deletable: boolean;
};

export type Shop = {
	id: string;
	name: string;
	icon: string;
	aliases?: string[];
	scope?: 'personal' | 'family';
	created_at: string;
};

export type Tag = {
	id: string;
	name: string;
	scope?: 'personal' | 'family';
	created_at: string;
};

export type TagRef = {
	id: string;
	name: string;
};

export type TransactionTemplate = {
	id: string;
	name: string;
	type: 'income' | 'expense' | 'transfer';
	wallet_id?: string | null;
	to_wallet_id?: string | null;
	category_id?: string | null;
	subcategory_id?: string | null;
	amount?: number | null;
	description?: string | null;
	shop_id?: string | null;
	icon?: string | null;
	sort_order: number;
	tags: TagRef[];
	created_at: string;
	updated_at: string;
};

export type TransactionTemplateUpsert = {
	name: string;
	type: 'income' | 'expense' | 'transfer';
	wallet_id?: string | null;
	to_wallet_id?: string | null;
	category_id?: string | null;
	subcategory_id?: string | null;
	amount?: number | null;
	description?: string | null;
	shop_id?: string | null;
	icon?: string | null;
	tag_ids?: string[];
};

export type Debtor = {
	id: string;
	name: string;
	scope?: 'personal' | 'family';
	created_at: string;
};

export type DebtorDetail = Debtor & {
	i_owe: number;
	owed_to_me: number;
	debts: Debt[];
	transactions: DebtTransaction[];
};

export type Debt = {
	id: string;
	debtor_id: string;
	debtor_name: string;
	direction: 'lent' | 'borrowed';
	amount: number;
	amount_display: string;
	affects_balance: boolean;
	debt_date: string;
	due_date: string;
	description: string | null;
	transaction_id: string | null;
	is_settled: boolean;
	settled_at: string | null;
	is_overdue: boolean;
	created_at: string;
	wallet_id?: string | null;
	wallet_name?: string | null;
	currency?: string;
};

export type Transfer = {
	group_id: string;
	from_wallet_id: string;
	to_wallet_id: string;
	amount: number;
	amount_display: string;
	to_amount?: number;
	to_amount_display?: string;
	from_currency?: string;
	to_currency?: string;
	rate?: string;
	commission: number;
	commission_display: string;
	description: string | null;
	transaction_date: string;
	kind: string;
	legs: Transaction[];
};

export function listTransactions(params?: Record<string, string>) {
	return request<TransactionList>(transactionsListPath(params)).then((res) => {
		indexTransactions(res.data);
		return res;
	});
}

export function getTransaction(id: string) {
	return request<Transaction>(`/api/v2/transactions/${id}`).then((tx) => {
		indexTransactions([tx]);
		return tx;
	});
}

export type TransactionChange = {
	id: number;
	action: 'upsert' | 'deleted';
	entity_id: string;
	occurred_at: string;
	transaction?: Transaction;
};

export type TransactionChanges = {
	server_time: string;
	since_id: number;
	has_more: boolean;
	changes: TransactionChange[];
};

export function listTransactionChanges(params?: {
	since_id?: number;
	since?: string;
	limit?: number;
	watermark?: boolean;
}) {
	const sp = new URLSearchParams();
	if (params?.since_id != null) sp.set('since_id', String(params.since_id));
	if (params?.since) sp.set('since', params.since);
	if (params?.limit != null) sp.set('limit', String(params.limit));
	if (params?.watermark) sp.set('watermark', '1');
	const q = sp.toString();
	return request<TransactionChanges>(`/api/v2/sync/transaction-changes${q ? `?${q}` : ''}`);
}

export type TransactionWritePayload = {
	wallet_id: string;
	type: 'income' | 'expense';
	amount: string;
	description?: string;
	category_id?: string;
	subcategory_id?: string;
	subcategory_name?: string;
	shop_id?: string;
	shop_name?: string;
	tag_ids?: string[];
	tag_names?: string[];
	transaction_date: string;
};

export function createTransaction(payload: TransactionWritePayload) {
	return request<Transaction>('/api/v2/transactions', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateTransaction(id: string, payload: TransactionWritePayload) {
	return request<Transaction>(`/api/v2/transactions/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

/** Hour and minute of a credit-linked payment. Calendar day stays on the server. */
export function updateCreditPaymentTime(id: string, time: string) {
	return request<Transaction>(`/api/v2/transactions/${id}/time`, {
		method: 'PUT',
		body: JSON.stringify({ time })
	});
}

export function deleteTransaction(id: string) {
	return request<void>(`/api/v2/transactions/${id}`, { method: 'DELETE' });
}

export function listRecurringOperations() {
	return request<RecurringOperation[]>('/api/v2/recurring-operations');
}

export function createRecurringOperation(payload: {
	type: 'income' | 'expense';
	amount: string;
	description?: string;
	wallet_id: string;
	category_id: string;
	subcategory_id?: string;
	period: 'week' | 'two_weeks' | 'month' | 'year';
	weekday?: number;
	day_of_month?: number;
	start_date: string;
	time_local?: string;
	active?: boolean;
}) {
	return request<RecurringOperation>('/api/v2/recurring-operations', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateRecurringOperation(
	id: string,
	payload: {
		type: 'income' | 'expense';
		amount: string;
		description?: string;
		wallet_id: string;
		category_id: string;
		subcategory_id?: string;
		period: 'week' | 'two_weeks' | 'month' | 'year';
		weekday?: number;
		day_of_month?: number;
		start_date: string;
		time_local?: string;
		active?: boolean;
	}
) {
	return request<RecurringOperation>(`/api/v2/recurring-operations/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function deleteRecurringOperation(id: string) {
	return request<void>(`/api/v2/recurring-operations/${id}`, { method: 'DELETE' });
}

export type SubscriptionPeriod = 'week' | 'two_weeks' | 'month' | 'quarter' | 'half_year' | 'year';

export type Subscription = {
	id: string;
	name: string;
	description: string | null;
	icon: string | null;
	website_url: string | null;
	amount: number;
	amount_display: string;
	wallet_id: string;
	wallet_name: string;
	subcategory_id: string | null;
	subcategory_name: string | null;
	subcategory_icon: string | null;
	period: SubscriptionPeriod;
	weekday: number | null;
	day_of_month: number | null;
	start_date: string;
	time_local: string;
	next_run_at: string;
	upcoming_run_ats: string[];
	last_run_at: string | null;
	active: boolean;
	created_at: string;
	updated_at: string;
};

export type SubscriptionSummary = {
	monthly_total: number;
	monthly_total_display: string;
	yearly_total: number;
	yearly_total_display: string;
	upcoming: Subscription[];
};

export type SubscriptionCandidateTransaction = {
	id: string;
	wallet_id: string;
	wallet_name: string;
	amount: number;
	amount_display: string;
	description: string | null;
	category_id: string | null;
	category_name: string | null;
	subcategory_id: string | null;
	subcategory_name: string | null;
	transaction_date: string;
	score: number;
	match_reasons: string[];
};

export type SubscriptionCandidateResult = {
	items: SubscriptionCandidateTransaction[];
	total: number;
};

export type SubscriptionUpsertPayload = {
	name: string;
	amount: string;
	description?: string;
	icon?: string;
	website_url?: string;
	wallet_id: string;
	period: SubscriptionPeriod;
	weekday?: number;
	day_of_month?: number;
	start_date: string;
	time_local?: string;
	active?: boolean;
	upcoming_run_ats?: string[];
	attach_transaction_id?: string;
};

export type SubscriptionPreviewUpcomingPayload = {
	period: SubscriptionPeriod;
	weekday?: number;
	day_of_month?: number;
	start_date: string;
	time_local?: string;
};

export function listSubscriptions() {
	return request<Subscription[]>('/api/v2/subscriptions');
}

export function getSubscriptionsSummary(params?: { upcoming_days?: number }) {
	const q = new URLSearchParams();
	if (params?.upcoming_days != null) q.set('upcoming_days', String(params.upcoming_days));
	const suffix = q.toString() ? `?${q}` : '';
	return request<SubscriptionSummary>(`/api/v2/subscriptions/summary${suffix}`);
}

export function previewSubscriptionUpcoming(payload: SubscriptionPreviewUpcomingPayload) {
	return request<{ upcoming_run_ats: string[] }>('/api/v2/subscriptions/preview-upcoming', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function createSubscription(payload: SubscriptionUpsertPayload) {
	return request<Subscription>('/api/v2/subscriptions', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateSubscription(id: string, payload: SubscriptionUpsertPayload) {
	return request<Subscription>(`/api/v2/subscriptions/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function deleteSubscription(id: string) {
	return request<void>(`/api/v2/subscriptions/${id}`, { method: 'DELETE' });
}

export function listSubscriptionCandidateTransactions(id: string, params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<SubscriptionCandidateResult>(
		`/api/v2/subscriptions/${id}/candidate-transactions${q}`
	);
}

export function attachSubscriptionTransactions(id: string, ids: string[]) {
	return request<{ attached_count: number; attached_ids: string[] }>(
		`/api/v2/subscriptions/${id}/attach-transactions`,
		{
			method: 'POST',
			body: JSON.stringify({ ids })
		}
	);
}

export function createSubscriptionFromRecurring(
	recurringId: string,
	payload?: {
		name?: string;
		description?: string;
		icon?: string;
		website_url?: string;
	}
) {
	return request<{ subscription: Subscription }>(
		`/api/v2/subscriptions/from-recurring/${recurringId}`,
		{
			method: 'POST',
			body: JSON.stringify(payload ?? {})
		}
	);
}

export type BudgetScope = 'category' | 'subcategory' | 'all_expense';

export type BudgetItem = {
	id: string;
	name: string;
	scope: BudgetScope;
	category_id?: string;
	category_name?: string;
	category_icon?: string;
	subcategory_id?: string;
	subcategory_name?: string;
	wallet_id?: string;
	wallet_name?: string;
	month?: string;
	copy_forward?: boolean;
	amount: number;
	amount_display: string;
	period: string;
	alert_at_percent: number;
	is_active: boolean;
	currency?: string;
	created_at: string;
	updated_at: string;
};

export type BudgetSummaryItem = BudgetItem & {
	planned: number;
	planned_display: string;
	spent: number;
	spent_display: string;
	remaining: number;
	remaining_display: string;
	percent: number;
	status: 'ok' | 'warning' | 'exceeded';
	children_planned?: number;
	children_planned_display?: string;
	children_spent?: number;
	children_spent_display?: string;
	period_start: string;
};

export type BudgetSummaryResponse = {
	items: BudgetSummaryItem[];
	month: string;
	can_copy_from_previous: boolean;
	available_currencies?: string[];
};

export function listBudgets(month?: string) {
	const q = month ? `?month=${encodeURIComponent(month)}` : '';
	return request<BudgetItem[]>(`/api/v2/budgets${q}`);
}

export function getBudgetSummary(month?: string, currency?: string, scope?: CatalogScope) {
	const q = new URLSearchParams();
	if (month) q.set('month', month);
	if (currency) q.set('currency', currency);
	if (scope && scope !== 'all') q.set('scope', scope);
	const qs = q.toString();
	return request<BudgetSummaryResponse>(`/api/v2/budgets/summary${qs ? `?${qs}` : ''}`);
}

export type BudgetSpentPreview = {
	spent: number;
	spent_display: string;
};

export function getBudgetSpentPreview(params: {
	month?: string;
	scope: BudgetScope;
	category_id?: string;
	subcategory_id?: string;
	wallet_id?: string;
	currency?: string;
}) {
	const q = new URLSearchParams();
	if (params.month) q.set('month', params.month);
	q.set('scope', params.scope);
	if (params.category_id) q.set('category_id', params.category_id);
	if (params.subcategory_id) q.set('subcategory_id', params.subcategory_id);
	if (params.wallet_id) q.set('wallet_id', params.wallet_id);
	if (params.currency) q.set('currency', params.currency);
	return request<BudgetSpentPreview>(`/api/v2/budgets/spent-preview?${q.toString()}`);
}

export function createBudget(
	payload: {
		name: string;
		scope: BudgetScope;
		category_id?: string;
		subcategory_id?: string;
		wallet_id?: string;
		amount: string;
		alert_at_percent?: number;
		is_active?: boolean;
		copy_forward?: boolean;
		currency?: string;
	},
	month?: string
) {
	const q = month ? `?month=${encodeURIComponent(month)}` : '';
	return request<BudgetItem>(`/api/v2/budgets${q}`, {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateBudget(
	id: string,
	payload: {
		name: string;
		scope: BudgetScope;
		category_id?: string;
		subcategory_id?: string;
		wallet_id?: string;
		amount: string;
		alert_at_percent?: number;
		is_active?: boolean;
		copy_forward?: boolean;
	},
	month?: string
) {
	const q = month ? `?month=${encodeURIComponent(month)}` : '';
	return request<BudgetItem>(`/api/v2/budgets/${id}${q}`, {
		method: 'PATCH',
		body: JSON.stringify(payload)
	});
}

export function deleteBudget(id: string) {
	return request<void>(`/api/v2/budgets/${id}`, { method: 'DELETE' });
}

export function copyBudgetToNextMonth(id: string) {
	return request<BudgetItem>(`/api/v2/budgets/${id}/copy-next`, { method: 'POST' });
}

export function copyBudgetsFromPreviousMonth(month: string) {
	return request<{ items: BudgetItem[] }>(
		`/api/v2/budgets/copy-from-previous?month=${encodeURIComponent(month)}`,
		{ method: 'POST' }
	);
}

export function createTransfer(payload: {
	from_wallet_id: string;
	to_wallet_id: string;
	amount: string;
	to_amount?: string;
	commission?: string;
	description?: string;
	transaction_date: string;
}) {
	return request<Transfer>('/api/v2/transfers', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateTransfer(
	groupId: string,
	payload: {
		from_wallet_id: string;
		to_wallet_id: string;
		amount: string;
		to_amount?: string;
		commission?: string;
		description?: string;
		transaction_date: string;
	}
) {
	return request<Transfer>(`/api/v2/transfers/${groupId}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function deleteTransfer(groupId: string) {
	return request<void>(`/api/v2/transfers/${groupId}`, { method: 'DELETE' });
}

export function getDashboard(scope?: CatalogScope) {
	const q = scope && scope !== 'all' ? `?scope=${encodeURIComponent(scope)}` : '';
	return request<Dashboard>(`/api/v2/dashboard${q}`).then((dash) => {
		indexTransactions(dash.recent_transactions);
		return dash;
	});
}

export function getStatsSummary(params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<StatsSummary>(`/api/v2/stats/summary${q}`);
}

export function getStatsByCategory(params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<{ items: StatsCategoryItem[] }>(`/api/v2/stats/by-category${q}`);
}

export function getStatsBySubcategory(params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<{ items: StatsSubcategoryItem[] }>(`/api/v2/stats/by-subcategory${q}`);
}

export function getStatsByPeriod(params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<{ items: StatsPeriodItem[] }>(`/api/v2/stats/by-period${q}`);
}

export function searchStats(params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<TransactionList>(`/api/v2/stats/search${q}`);
}

export function getStatsContext(params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<StatsContext>(`/api/v2/stats/context${q}`);
}

export function getStatsNetWorth(params?: Record<string, string>) {
	const q = params ? '?' + new URLSearchParams(params).toString() : '';
	return request<StatsNetWorthResponse>(`/api/v2/stats/net-worth${q}`);
}

export function getWalletsSummary() {
	return request<WalletsSummary>('/api/v2/wallets/summary');
}

export function getWalletBalance(id: string) {
	return request<WalletBalanceSummary>(`/api/v2/wallets/${id}/balance`).catch((err) => {
		if (!isOfflineFetchError(err)) throw err;
		const found = findCachedWalletBalance(id);
		if (found) return found;
		throw err;
	});
}

export function listMerchants(scope?: CatalogScope) {
	const q = scope && scope !== 'all' ? `?scope=${encodeURIComponent(scope)}` : '';
	return request<Shop[]>(`/api/v2/shops${q}`)
		.then((rows) => {
			if (rows.length > 0 || !isServerOfflineMode()) return rows;
			return readRefCache<Shop[]>('/api/v2/shops') ?? rows;
		})
		.catch((err) => {
			if (!isOfflineFetchError(err)) throw err;
			return (
				readRefCache<Shop[]>('/api/v2/shops') ??
				readRefCache<UIMeta>('/api/v2/ui/meta')?.shops ??
				[]
			);
		});
}

export function createMerchant(
	name: string,
	icon?: string,
	aliases?: string[],
	scope?: 'personal' | 'family'
) {
	const body: { name: string; icon: string; aliases?: string[]; scope?: 'personal' | 'family' } = {
		name,
		icon: icon?.trim() || 'default'
	};
	if (scope) body.scope = scope;
	if (aliases !== undefined) body.aliases = aliases;
	return request<Shop>('/api/v2/shops', {
		method: 'POST',
		body: JSON.stringify(body)
	});
}

export function updateMerchant(id: string, name: string, icon?: string, aliases?: string[]) {
	const body: { name: string; icon: string; aliases?: string[] } = {
		name,
		icon: icon?.trim() || 'default'
	};
	if (aliases !== undefined) body.aliases = aliases;
	return request<Shop>(`/api/v2/shops/${id}`, {
		method: 'PUT',
		body: JSON.stringify(body)
	});
}

export function mergeMerchants(id: string, sourceIds: string[]) {
	return request<Shop>(`/api/v2/shops/${id}/merge`, {
		method: 'POST',
		body: JSON.stringify({ source_ids: sourceIds })
	});
}

export function deleteMerchant(id: string) {
	return request<void>(`/api/v2/shops/${id}`, { method: 'DELETE' });
}

export function listTags(q?: string, scope?: CatalogScope) {
	const qs = new URLSearchParams();
	if (q?.trim()) qs.set('q', q.trim());
	if (scope && scope !== 'all') qs.set('scope', scope);
	const params = qs.toString() ? `?${qs.toString()}` : '';
	return request<Tag[]>(`/api/v2/tags${params}`)
		.then((rows) => {
			if (rows.length > 0 || !isServerOfflineMode() || params) return rows;
			return readRefCache<Tag[]>('/api/v2/tags') ?? rows;
		})
		.catch((err) => {
			if (!isOfflineFetchError(err)) throw err;
			if (params) return [];
			return (
				readRefCache<Tag[]>('/api/v2/tags') ?? readRefCache<UIMeta>('/api/v2/ui/meta')?.tags ?? []
			);
		});
}

export function createTag(name: string, scope?: 'personal' | 'family') {
	return request<Tag>('/api/v2/tags', {
		method: 'POST',
		body: JSON.stringify(scope ? { name, scope } : { name })
	});
}

export function updateTag(id: string, name: string) {
	return request<Tag>(`/api/v2/tags/${id}`, {
		method: 'PUT',
		body: JSON.stringify({ name })
	});
}

export function deleteTag(id: string) {
	return request<void>(`/api/v2/tags/${id}`, { method: 'DELETE' });
}

export function listTransactionTemplates() {
	return request<TransactionTemplate[]>('/api/v2/transaction-templates');
}

export function getTransactionTemplate(id: string) {
	return request<TransactionTemplate>(`/api/v2/transaction-templates/${id}`);
}

export function createTransactionTemplate(payload: TransactionTemplateUpsert) {
	return request<TransactionTemplate>('/api/v2/transaction-templates', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateTransactionTemplate(id: string, payload: TransactionTemplateUpsert) {
	return request<TransactionTemplate>(`/api/v2/transaction-templates/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function deleteTransactionTemplate(id: string) {
	return request<void>(`/api/v2/transaction-templates/${id}`, { method: 'DELETE' });
}

export function reorderTransactionTemplates(ids: string[]) {
	return request<TransactionTemplate[]>('/api/v2/transaction-templates/reorder', {
		method: 'PUT',
		body: JSON.stringify({ ids })
	});
}

export function listCategoryRules() {
	return request<CategoryRule[]>('/api/v2/category-rules');
}

export function createCategoryRule(payload: CategoryRuleUpsert) {
	return request<CategoryRule>('/api/v2/category-rules', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateCategoryRule(id: string, payload: CategoryRuleUpsert) {
	return request<CategoryRule>(`/api/v2/category-rules/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function deleteCategoryRule(id: string) {
	return request<void>(`/api/v2/category-rules/${id}`, { method: 'DELETE' });
}

export function reorderCategoryRules(ids: string[]) {
	return request<CategoryRule[]>('/api/v2/category-rules/order', {
		method: 'PUT',
		body: JSON.stringify({ ids })
	});
}

export function evaluateCategoryRules(payload: {
	description?: string;
	category_id?: string;
	subcategory_id?: string;
}) {
	return request<CategoryRuleEvaluateResult>('/api/v2/category-rules/evaluate', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function listInboxTransactions(params?: { page?: number; limit?: number; sort?: string }) {
	const qs = new URLSearchParams();
	if (params?.page) qs.set('page', String(params.page));
	if (params?.limit) qs.set('limit', String(params.limit));
	if (params?.sort) qs.set('sort', params.sort);
	const q = qs.toString();
	return request<{ data: Transaction[]; meta: { page: number; limit: number; total: number } }>(
		`/api/v2/transactions/inbox${q ? `?${q}` : ''}`
	);
}

export function getInboxCount() {
	return request<{ count: number }>('/api/v2/transactions/inbox/count');
}

export function listDebtors(scope?: CatalogScope) {
	const q = scope && scope !== 'all' ? `?scope=${encodeURIComponent(scope)}` : '';
	return request<Debtor[]>(`/api/v2/debtors${q}`)
		.then((rows) => {
			if (rows.length > 0 || !isServerOfflineMode()) return rows;
			return readRefCache<Debtor[]>('/api/v2/debtors') ?? rows;
		})
		.catch((err) => {
			if (!isOfflineFetchError(err)) throw err;
			const cached =
				readRefCache<Debtor[]>('/api/v2/debtors') ??
				readRefCache<UIMeta>('/api/v2/ui/meta')?.debtors ??
				[];
			if (!scope || scope === 'all') return cached;
			return cached.filter((d) => (d.scope ?? 'personal') === scope);
		});
}

export function getDebtor(id: string) {
	return request<DebtorDetail>(`/api/v2/debtors/${id}`)
		.then((detail) => {
			if (!isServerOfflineMode()) return detail;
			return resolveDebtorDetailOffline(id) ?? detail;
		})
		.catch((err) => {
			if (!isOfflineFetchError(err)) throw err;
			const built = resolveDebtorDetailOffline(id);
			if (built) return built;
			throw err;
		});
}

export function createDebtor(name: string, scope?: 'personal' | 'family') {
	return request<Debtor>('/api/v2/debtors', {
		method: 'POST',
		body: JSON.stringify(scope ? { name, scope } : { name })
	});
}

export function listDebts(params?: { settled?: string }) {
	const q = params?.settled !== undefined ? `?settled=${params.settled}` : '';
	return request<Debt[]>(`/api/v2/debts${q}`);
}

export function getDebt(id: string) {
	return request<Debt>(`/api/v2/debts/${id}`).catch((err) => {
		if (!isOfflineFetchError(err)) throw err;
		const found = findCachedDebt(id);
		if (found) return found;
		throw err;
	});
}

export function createDebt(payload: {
	debtor_id?: string;
	debtor_name?: string;
	direction: 'lent' | 'borrowed';
	amount: string;
	debt_date: string;
	due_date: string;
	affects_balance: boolean;
	description?: string;
	wallet_id?: string;
}) {
	return request<Debt>('/api/v2/debts', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function settleDebt(
	id: string,
	payload: {
		amount?: string;
		settled_at: string;
		affects_balance: boolean;
		wallet_id?: string;
	}
) {
	return request<Debt>(`/api/v2/debts/${id}/settle`, {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function deleteDebt(id: string) {
	return request<void>(`/api/v2/debts/${id}`, { method: 'DELETE' });
}

export function getDebtsSummary() {
	return request<DebtsSummary>('/api/v2/debts/summary');
}

export type CreditPayment = {
	id: string;
	credit_id: string;
	transaction_id: string | null;
	transaction_kind?: string | null;
	amount: number;
	amount_display: string;
	payment_date: string;
	kind: 'scheduled' | 'early' | 'auto' | 'retroactive';
	is_applied: boolean;
	exclude_from_stats: boolean;
	created_at: string;
};

export type SchedulePreviewEntry = {
	payment_date: string;
	amount: number;
	amount_display?: string;
};

export type Credit = {
	id: string;
	name: string | null;
	credit_kind?: 'consumer' | 'mortgage';
	principal_amount: number;
	principal_amount_display: string;
	property_price?: number | null;
	property_price_display?: string | null;
	down_payment?: number;
	down_payment_display?: string;
	down_payment_affects_balance?: boolean;
	down_payment_transaction_id?: string | null;
	principal_affects_balance?: boolean;
	principal_transaction_id?: string | null;
	issue_date: string;
	term_months: number;
	interest_rate: number;
	payment_interval: 'month' | 'week' | 'two_weeks' | 'manual';
	paid_amount: number;
	paid_amount_display: string;
	monthly_payment: number;
	monthly_payment_display: string;
	remaining_amount: number;
	remaining_amount_display: string;
	debit_wallet_id: string;
	debit_wallet_name: string;
	debit_time_local?: string | null;
	bank_id?: string | null;
	bank_name?: string | null;
	bank_id_locked?: boolean;
	added_retroactively: boolean;
	recorded_at: string;
	status: 'active' | 'closed';
	closed_at: string | null;
	is_installment: boolean;
	next_payment_date?: string | null;
	next_payment_amount?: number | null;
	schedule?: CreditPayment[];
	created_at: string;
	updated_at: string;
};

export function listCredits(params?: { status?: string }) {
	const q = params?.status ? `?status=${params.status}` : '';
	return request<Credit[]>(`/api/v2/credits${q}`);
}

export function getCredit(id: string) {
	return request<Credit>(`/api/v2/credits/${id}`).catch((err) => {
		if (!isOfflineFetchError(err)) throw err;
		const found = findCachedCredit(id);
		if (found) return found;
		throw err;
	});
}

export function createCredit(payload: Record<string, unknown>) {
	return request<Credit>('/api/v2/credits', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function updateCredit(id: string, payload: Record<string, unknown>) {
	return request<Credit>(`/api/v2/credits/${id}`, {
		method: 'PUT',
		body: JSON.stringify(payload)
	});
}

export function addCreditPayment(
	id: string,
	payload: { amount?: string; payment_date?: string; wallet_id?: string; transaction_id?: string }
) {
	return request<Credit>(`/api/v2/credits/${id}/payments`, {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function deleteCreditPayment(creditId: string, paymentId: string) {
	return request<Credit>(`/api/v2/credits/${creditId}/payments/${paymentId}`, { method: 'DELETE' });
}

export function updateCreditSchedule(
	creditId: string,
	payload: { payments: { id: string; amount: string }[] }
) {
	return request<Credit>(`/api/v2/credits/${creditId}/schedule`, {
		method: 'PATCH',
		body: JSON.stringify(payload)
	});
}

export function completeCredit(
	id: string,
	payload: { affects_balance: boolean; payment_date: string }
) {
	return request<Credit>(`/api/v2/credits/${id}/close`, {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export function deleteCredit(id: string, mode: 'cascade' | 'keep_transactions') {
	return request<void>(`/api/v2/credits/${id}?mode=${mode}`, { method: 'DELETE' });
}

export function previewCreditSchedule(payload: Record<string, unknown>) {
	return request<{
		schedule_preview: SchedulePreviewEntry[];
		calculated_monthly_payment: number;
		calculated_monthly_payment_display: string;
		effective_monthly_payment: number;
		effective_monthly_payment_display: string;
		user_set_monthly_payment: boolean;
	}>('/api/v2/credits/schedule/preview', {
		method: 'POST',
		body: JSON.stringify(payload)
	});
}

export type ImportPreviewItem = {
	row: number;
	action: 'create_expense' | 'create_income' | 'create_transfer';
	wallet?: string;
	to_wallet?: string;
	amount: number;
	category?: string;
	subcategory?: string;
	date: string;
	description?: string;
};

export type ImportRowError = {
	row: number;
	message: string;
};

export type WalletMappingSuggestion = {
	file_name: string;
	mode: 'create' | 'existing';
	wallet_id?: string;
	wallet_name?: string;
	wallet_type?: WalletType;
	bank_id?: string;
	credit_limit?: string;
	initial_balance?: string;
};

export type CategoryMappingSuggestion = {
	file_name: string;
	type: 'expense' | 'income';
	mode: 'create' | 'existing';
	category_id?: string;
	category_name?: string;
};

export type CategoryMapEntry = {
	mode: 'create' | 'existing';
	category_id?: string;
};

export type SubcategoryMappingSuggestion = {
	file_category: string;
	file_subcategory: string;
	type: 'expense' | 'income';
	mode: 'create' | 'existing';
	subcategory_id?: string;
	subcategory_name?: string;
};

export type SubcategoryMapEntry = {
	mode: 'create' | 'existing';
	subcategory_id?: string;
};

export type ImportReport = {
	total_rows: number;
	processed_rows?: number;
	valid_rows: number;
	transfer_rows?: number;
	list_rows?: number;
	skipped_duplicates: number;
	created_transactions?: number;
	errors: ImportRowError[];
	logs?: string[];
	preview: ImportPreviewItem[];
	wallets_to_create: string[];
	wallet_mappings: WalletMappingSuggestion[];
	category_mappings: CategoryMappingSuggestion[];
	subcategory_mappings: SubcategoryMappingSuggestion[];
	categories_to_create: string[];
};

export type ImportJob = {
	id: string;
	filename: string;
	status: 'queued' | 'running' | 'done' | 'failed';
	error_message?: string;
	report?: ImportReport;
	created_at: string;
	started_at?: string;
	finished_at?: string;
};

export type WalletMapEntry = {
	mode: 'create' | 'existing';
	wallet_id?: string;
	wallet_type?: WalletType;
	bank_id?: string;
	credit_limit?: string;
	initial_balance?: string;
	opened_on?: string;
	target_amount?: string;
	target_date?: string;
	interest_rate?: number;
	interest_period?: string;
	interest_anchor?: string;
	interest_time_local?: string;
	alert_at_percent?: number;
};

export type ImportOptions = {
	file: File;
	preset?: 'buhgalter' | 'cubux' | 'custom';
	deduplicate?: boolean;
	confirm?: boolean;
	column_map?: Record<string, string>;
	wallet_map?: Record<string, WalletMapEntry>;
	category_map?: Record<string, CategoryMapEntry>;
	subcategory_map?: Record<string, SubcategoryMapEntry>;
	auto_subcategory?: boolean;
	idempotencyKey?: string;
};

function importFormData(opts: ImportOptions): FormData {
	const form = new FormData();
	form.append('file', opts.file);
	form.append('preset', opts.preset ?? 'buhgalter');
	form.append('deduplicate', String(opts.deduplicate ?? true));
	form.append('auto_subcategory', String(opts.auto_subcategory ?? true));
	if (opts.confirm) form.append('confirm', 'true');
	if (opts.column_map) form.append('column_map', JSON.stringify(opts.column_map));
	if (opts.wallet_map) form.append('wallet_map', JSON.stringify(opts.wallet_map));
	if (opts.category_map) form.append('category_map', JSON.stringify(opts.category_map));
	if (opts.subcategory_map) form.append('subcategory_map', JSON.stringify(opts.subcategory_map));
	return form;
}

export function previewImport(opts: ImportOptions) {
	return request<ImportReport>('/api/v2/import/preview', {
		method: 'POST',
		body: importFormData(opts)
	});
}

export function peekImportHeaders(file: File) {
	const form = new FormData();
	form.append('file', file);
	return request<{ headers: string[] }>('/api/v2/import/headers', {
		method: 'POST',
		body: form
	});
}

export function commitImport(opts: ImportOptions) {
	const headers: Record<string, string> = {};
	if (opts.idempotencyKey) headers['Idempotency-Key'] = opts.idempotencyKey;
	return request<ImportReport>('/api/v2/import', {
		method: 'POST',
		headers,
		body: importFormData({ ...opts, confirm: true })
	});
}

export function createImportJob(opts: ImportOptions) {
	const headers: Record<string, string> = {};
	if (opts.idempotencyKey) headers['Idempotency-Key'] = opts.idempotencyKey;
	return request<ImportJob>('/api/v2/import/jobs', {
		method: 'POST',
		headers,
		body: importFormData({ ...opts, confirm: true })
	});
}

export function getImportJob(id: string) {
	return request<ImportJob>(`/api/v2/import/jobs/${encodeURIComponent(id)}`);
}

export type ReceiptItem = {
	name: string;
	quantity: number;
	price: number;
	sum: number;
};

export type ParsedReceipt = {
	fiscal_drive_number: string;
	fiscal_document_number: string;
	fiscal_sign: string;
	date_time: string;
	total_sum: number;
	store_name: string;
	user_inn?: string;
	retail_place?: string;
	items: ReceiptItem[];
	check_url: string;
	already_imported?: boolean;
	already_in_ledger?: boolean;
};

export type ReceiptDetailItem = ReceiptItem & {
	category_name?: string;
	subcategory_name?: string;
};

export type ReceiptDetail = {
	id: string;
	store_name?: string;
	fiscal_document_number: string;
	fiscal_drive_number: string;
	fiscal_sign: string;
	transaction_date: string;
	total_sum: number;
	total_sum_display: string;
	items: ReceiptDetailItem[];
	check_url: string;
	highlight_item_index?: number;
	user_inn?: string;
	retail_place?: string;
};

export function parseReceipt(qr: string) {
	return request<ParsedReceipt>('/api/v2/receipts/parse', {
		method: 'POST',
		body: JSON.stringify({ qr })
	});
}

export type ReceiptScanJob = {
	id: string;
	status: 'queued' | 'running' | 'done' | 'failed';
	error_message?: string;
	result?: ParsedReceipt;
	created_at?: string;
	started_at?: string;
	finished_at?: string;
};

export async function createReceiptScanJob(file: File) {
	const image = await compressReceiptPhoto(file);
	const form = new FormData();
	form.append('image', image);
	return request<ReceiptScanJob>('/api/v2/receipts/scan-jobs', {
		method: 'POST',
		body: form
	});
}

export function getReceiptScanJob(id: string) {
	const nonce = Date.now();
	return request<ReceiptScanJob>(`/api/v2/receipts/scan-jobs/${encodeURIComponent(id)}?_=${nonce}`);
}

export async function pollReceiptScanJob(
	id: string,
	opts?: {
		intervalMs?: number;
		timeoutMs?: number;
		onStatus?: (job: ReceiptScanJob) => void;
		shouldAbort?: () => boolean;
	}
): Promise<ParsedReceipt> {
	const intervalMs = opts?.intervalMs ?? 350;
	const deadline = Date.now() + (opts?.timeoutMs ?? 180_000);
	for (;;) {
		if (opts?.shouldAbort?.()) {
			throw new ApiError('ERR_ABORTED', 'Aborted', 0);
		}
		if (Date.now() > deadline) {
			throw new ApiError('ERR_RECEIPT_SCAN', 'ERR_RECEIPT_SCAN', 504);
		}
		const job = await getReceiptScanJob(id);
		opts?.onStatus?.(job);
		if (job.status === 'done') {
			if (job.result) {
				return job.result;
			}
			await new Promise((resolve) => setTimeout(resolve, intervalMs));
			continue;
		}
		if (job.status === 'failed') {
			const code = job.error_message ?? 'ERR_RECEIPT_SCAN';
			throw new ApiError(code, code, 400);
		}
		await new Promise((resolve) => setTimeout(resolve, intervalMs));
	}
}

export function importReceipt(payload: {
	wallet_id: string;
	fiscal_drive_number: string;
	fiscal_document_number: string;
	fiscal_sign: string;
	receipt: ParsedReceipt;
	items: Array<{
		index: number;
		category_id?: string;
		subcategory_id?: string | null;
		include: boolean;
	}>;
}) {
	return request<{ receipt_import_id: string; transactions: Transaction[] }>(
		'/api/v2/receipts/import',
		{
			method: 'POST',
			body: JSON.stringify(payload)
		}
	);
}

export function detachReceipt(transactionId: string) {
	return request<{ transaction: Transaction }>('/api/v2/receipts/detach', {
		method: 'POST',
		body: JSON.stringify({ transaction_id: transactionId })
	});
}

export function attachReceipt(payload: {
	transaction_id: string;
	fiscal_drive_number: string;
	fiscal_document_number: string;
	fiscal_sign: string;
	receipt: ParsedReceipt;
	items: Array<{
		index: number;
		category_id?: string;
		subcategory_id?: string | null;
		include: boolean;
	}>;
	acknowledge_sum_mismatch?: boolean;
}) {
	return request<{ receipt_import_id: string; transaction: Transaction }>(
		'/api/v2/receipts/attach',
		{
			method: 'POST',
			body: JSON.stringify(payload)
		}
	);
}

export function getReceipt(id: string, transactionId?: string) {
	const q = transactionId ? `?transaction_id=${encodeURIComponent(transactionId)}` : '';
	return request<ReceiptDetail>(`/api/v2/receipts/${id}${q}`);
}

export { exportCSVUrl };
