import { writable } from 'svelte/store';

export const sessionExpiredTick = writable(0);

let notifyLocked = false;

export function isPublicAppRoute(pathname: string): boolean {
	return (
		pathname === '/setup' ||
		pathname === '/login' ||
		pathname === '/register' ||
		pathname === '/server-setup'
	);
}

const API_401_EXEMPT = [
	'/api/v2/auth/login',
	'/api/v2/auth/register',
	'/api/v2/auth/logout',
	'/api/v2/setup',
	'/api/v2/setup/status',
	'/api/v2/version/check'
];

export function shouldRedirectApi401(apiPath: string): boolean {
	return !API_401_EXEMPT.some((prefix) => apiPath === prefix || apiPath.startsWith(`${prefix}/`));
}

export function notifySessionExpired(): void {
	if (notifyLocked) return;
	notifyLocked = true;
	sessionExpiredTick.update((n) => n + 1);
	setTimeout(() => {
		notifyLocked = false;
	}, 500);
}

export function resetSessionExpiredSignal(): void {
	sessionExpiredTick.set(0);
}
