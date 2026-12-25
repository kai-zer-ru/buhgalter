<script lang="ts">
	import { onMount } from 'svelte';
	import { get } from 'svelte/store';
	import { afterNavigate, goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/stores';
	import { _ } from 'svelte-i18n';
	import { ApiError, getDashboard, getSetupStatus, listCurrencies } from '$lib/api/client';
	import { readInboxCount } from '$lib/stores/inbox-count';
	import { refCacheTick } from '$lib/ref-cache';
	import { loadUser, logout, user, hasRecentSession, clearSessionHint } from '$lib/stores/auth';
	import {
		LOGIN_NEXT_PARAM,
		loginHrefFor,
		parsePostLoginPath
	} from '$lib/auth/post-login-redirect';
	import { isPublicAppRoute, sessionExpiredTick } from '$lib/auth/session-expired';
	import { familyMe, familyNavLabelKey } from '$lib/family/membership';
	import { invalidateApiCache } from '$lib/api/cache';
	import {
		clearFeatures,
		featureFlags,
		featureRequiredForPath,
		isFeatureEnabled
	} from '$lib/features';
	import { clearRefCache, setRefCacheUserId } from '$lib/ref-cache';
	import { disconnectRealtime } from '$lib/realtime';
	import { registerServiceWorker } from '$lib/pwa';
	import { initTheme, syncThemeFromUser } from '$lib/stores/theme';
	import { initUiStyle } from '$lib/ui-style';
	import { setLocale } from '$lib/i18n';
	import ConfirmDialog from '$lib/components/ConfirmDialog.svelte';
	import PromptDialog from '$lib/components/PromptDialog.svelte';
	import WalletTransferConfirmDialog from '$lib/components/WalletTransferConfirmDialog.svelte';
	import UpdateAvailableModal from '$lib/components/UpdateAvailableModal.svelte';
	import AppIcon from '$lib/components/AppIcon.svelte';
	import IconButton from '$lib/components/IconButton.svelte';
	import NavDropdown, { type NavDropdownItem } from '$lib/components/NavDropdown.svelte';
	import ToastContainer from '$lib/components/ToastContainer.svelte';
	import AdminPasswordResetBanner from '$lib/components/AdminPasswordResetBanner.svelte';
	import AdminPendingUsersBanner from '$lib/components/AdminPendingUsersBanner.svelte';
	import { checkForVersionUpdate, type PendingVersionUpdate } from '$lib/version-check';
	import './layout.css';

	let { children } = $props();
	let ready = $state(false);
	let bootstrapDone = $state(false);
	let bootError = $state<string | null>(null);
	let navOpen = $state(false);
	let mobileNavView = $state<'root' | 'other' | 'settings' | 'admin'>('root');
	let pendingUpdate = $state<PendingVersionUpdate | null>(null);
	let headerEl = $state<HTMLElement | undefined>();

	afterNavigate(() => {
		navOpen = false;
		mobileNavView = 'root';
	});

	function closeNav() {
		navOpen = false;
		mobileNavView = 'root';
	}

	$effect(() => {
		const el = headerEl;
		if (!el || typeof ResizeObserver === 'undefined') return;

		const update = () => {
			el.style.setProperty('--header-height', `${el.getBoundingClientRect().height}px`);
		};
		update();

		const observer = new ResizeObserver(update);
		observer.observe(el);
		return () => observer.disconnect();
	});

	const path = $derived($page.url.pathname);
	const isSetup = $derived(path === '/setup');

	let inboxCountFromDashboard = $state(0);

	const inboxCount = $derived.by(() => {
		void $refCacheTick;
		void $user?.id;
		return Math.max(readInboxCount(), inboxCountFromDashboard);
	});

	$effect(() => {
		if (!$user || bootError) return;
		void getDashboard()
			.then((d) => {
				const n = d.inbox_count;
				inboxCountFromDashboard = typeof n === 'number' && n > 0 ? n : 0;
			})
			.catch(() => {});
	});

	$effect(() => {
		if ($sessionExpiredTick === 0) return;
		disconnectRealtime();
		clearSessionHint();
		clearRefCache();
		clearFeatures();
		setRefCacheUserId(null);
		user.set(null);
		invalidateApiCache();
		if (ready && !bootError && !isPublicAppRoute(path)) {
			void goto(resolve(loginHrefFor(path, $page.url.search) as '/'), { replaceState: true });
		}
	});

	$effect(() => {
		if (!bootstrapDone || !ready || bootError) return;
		if (isPublicAppRoute(path)) return;
		if ($user === null) {
			void goto(resolve(loginHrefFor(path, $page.url.search) as '/'), { replaceState: true });
		}
	});

	$effect(() => {
		if (!ready || bootError || !$user || !$featureFlags) return;
		if (path === '/feature-disabled') return;
		const required = featureRequiredForPath(path);
		if (required && !isFeatureEnabled(required, $featureFlags)) {
			void goto(resolve('/feature-disabled'), { replaceState: true });
		}
	});

	type NavItem = {
		href: string;
		labelKey: string;
		mobileOnly?: boolean;
		feature?: string;
		isActive: (pathname: string, search: URLSearchParams) => boolean;
	};

	const flatNavItemsAll: NavItem[] = [
		{
			href: resolve('/'),
			labelKey: 'nav.home',
			isActive: (p) => p === '/'
		},
		{
			href: resolve('/transactions'),
			labelKey: 'nav.transactions',
			isActive: (p) => p.startsWith('/transactions') && !p.startsWith('/transactions/inbox')
		},
		{
			href: resolve('/budget'),
			labelKey: 'nav.budget',
			feature: 'budget',
			isActive: (p) => p.startsWith('/budget')
		},
		{
			href: resolve('/stats'),
			labelKey: 'nav.stats',
			feature: 'stats',
			isActive: (p) => p.startsWith('/stats')
		}
	];

	const otherNavItemsAll: (NavDropdownItem & { feature?: string })[] = [
		{
			path: '/transactions/inbox',
			labelKey: 'nav.inbox',
			isActive: (p) => p.startsWith('/transactions/inbox')
		},
		{
			path: '/wallets',
			labelKey: 'nav.wallets',
			isActive: (p) => p.startsWith('/wallets')
		},
		{
			path: '/debts',
			labelKey: 'nav.debts',
			feature: 'debts',
			isActive: (p) => p.startsWith('/debts') || p.startsWith('/debtors')
		},
		{
			path: '/credits',
			labelKey: 'nav.credits',
			feature: 'credits',
			isActive: (p) => p.startsWith('/credits')
		},
		{
			path: '/categories',
			labelKey: 'nav.categories',
			isActive: (p) => p.startsWith('/categories')
		},
		{
			path: '/shops',
			labelKey: 'nav.shops',
			feature: 'shops_tags',
			isActive: (p) => p.startsWith('/shops')
		},
		{
			path: '/tags',
			labelKey: 'nav.tags',
			feature: 'shops_tags',
			isActive: (p) => p.startsWith('/tags')
		},
		{
			path: '/recurring-operations',
			labelKey: 'nav.recurring',
			feature: 'recurring',
			isActive: (p) => p.startsWith('/recurring-operations')
		},
		{
			path: '/subscriptions',
			labelKey: 'nav.subscriptions',
			feature: 'subscriptions',
			isActive: (p) => p.startsWith('/subscriptions')
		},
		{
			path: '/transaction-templates',
			labelKey: 'settings.tab.templates',
			feature: 'transaction_templates',
			isActive: (p) => p.startsWith('/transaction-templates')
		},
		{
			path: '/category-rules',
			labelKey: 'categoryRules.title',
			isActive: (p) => p.startsWith('/category-rules')
		}
	];

	const settingsNavItemsAll: (NavDropdownItem & { feature?: string })[] = [
		{
			path: '/settings',
			labelKey: 'settings.tab.profile',
			isActive: (p) => p === '/settings'
		},
		{
			path: '/settings/password',
			labelKey: 'settings.tab.password',
			isActive: (p) => p === '/settings/password'
		},
		{
			path: '/settings/tokens',
			labelKey: 'settings.tab.tokens',
			isActive: (p) => p === '/settings/tokens'
		},
		{
			path: '/settings/family',
			labelKey: 'settings.tab.family',
			feature: 'family',
			isActive: (p) => p.startsWith('/settings/family')
		},
		{
			path: '/settings/notifications',
			labelKey: 'settings.tab.notifications',
			feature: 'notifications',
			isActive: (p) => p === '/settings/notifications'
		},
		{
			path: '/settings/import',
			labelKey: 'settings.tab.import',
			feature: 'import_export',
			isActive: (p) => p === '/settings/import'
		}
	];

	const flatNavItems = $derived(
		flatNavItemsAll.filter((item) => !item.feature || isFeatureEnabled(item.feature, $featureFlags))
	);
	const otherNavItems = $derived.by(() => {
		void $featureFlags;
		return otherNavItemsAll.filter(
			(item) =>
				(!item.feature || isFeatureEnabled(item.feature, $featureFlags)) &&
				(item.labelKey !== 'nav.inbox' || inboxCount > 0)
		);
	});
	const settingsNavItems = $derived(
		settingsNavItemsAll
			.filter((item) => !item.feature || isFeatureEnabled(item.feature, $featureFlags))
			.map((item) =>
				item.path === '/settings/family'
					? { ...item, labelKey: familyNavLabelKey($familyMe) }
					: item
			)
	);

	const adminNavItems: NavDropdownItem[] = [
		{
			path: '/admin',
			labelKey: 'admin.tab.system',
			isActive: (p) => p === '/admin'
		},
		{
			path: '/admin/features',
			labelKey: 'admin.tab.features',
			isActive: (p) => p.startsWith('/admin/features')
		},
		{
			path: '/admin/users',
			labelKey: 'admin.tab.users',
			isActive: (p) => p.startsWith('/admin/users')
		},
		{
			path: '/admin/backups',
			labelKey: 'admin.tab.backups',
			isActive: (p) => p.startsWith('/admin/backups')
		},
		{
			path: '/admin/diagnostics',
			labelKey: 'admin.tab.diagnostics',
			isActive: (p) => p.startsWith('/admin/diagnostics')
		}
	];

	function isOtherGroupActive(p: string) {
		return (
			p.startsWith('/transactions/inbox') ||
			p.startsWith('/category-rules') ||
			p.startsWith('/wallets') ||
			p.startsWith('/debts') ||
			p.startsWith('/debtors') ||
			p.startsWith('/credits') ||
			p.startsWith('/categories') ||
			p.startsWith('/shops') ||
			p.startsWith('/tags') ||
			p.startsWith('/recurring-operations') ||
			p.startsWith('/subscriptions') ||
			p.startsWith('/transaction-templates')
		);
	}

	function otherNavItemBadge(labelKey: string): number | undefined {
		if (labelKey === 'nav.inbox' && inboxCount > 0) return inboxCount;
		return undefined;
	}

	function isSettingsGroupActive(p: string) {
		return p === '/settings' || p.startsWith('/settings/');
	}

	function isAdminGroupActive(p: string) {
		return p === '/admin' || p.startsWith('/admin/');
	}

	function mobileSubmenuTitle() {
		if (mobileNavView === 'other') return $_('nav.other');
		if (mobileNavView === 'settings') return $_('nav.settings');
		return $_('nav.admin');
	}

	function mobileSubmenuItems(): NavDropdownItem[] {
		if (mobileNavView === 'other') return otherNavItems;
		if (mobileNavView === 'settings') return settingsNavItems;
		return adminNavItems;
	}

	function navLinkClass(active: boolean, base: string) {
		return active ? `${base} nav-link-active` : base;
	}

	function isNavItemActive(item: NavItem) {
		return item.isActive(path, $page.url.searchParams);
	}

	function isDropdownItemActive(item: NavDropdownItem) {
		return item.isActive ? item.isActive(path) : path === item.path;
	}

	async function goReady(route: string) {
		await goto(resolve(route as '/'));
		ready = true;
	}

	async function bootstrap() {
		bootError = null;
		bootstrapDone = false;
		const softBoot = get(user) !== null && hasRecentSession();
		if (!softBoot) {
			ready = false;
		}

		initTheme();
		initUiStyle();

		const currentPath = $page.url.pathname;
		const currentSearch = $page.url.search;
		try {
			const status = await getSetupStatus();
			if (status.restore_running) {
				const dest =
					status.restore_job?.source === 'setup' || !status.configured
						? '/setup'
						: '/admin/backups';
				if (currentPath !== dest) {
					await goReady(dest);
					return;
				}
				ready = true;
				return;
			}
			if (!status.configured && currentPath !== '/setup') {
				await goReady('/setup');
				return;
			}
			if (status.configured && currentPath === '/setup') {
				await goReady('/login');
				return;
			}

			if (status.configured && !['/setup', '/login', '/register'].includes(currentPath)) {
				const auth = await loadUser();
				if (auth === 'unauthorized') {
					await goReady(loginHrefFor(currentPath, currentSearch));
					return;
				}
				if (auth === 'network') {
					ready = true;
					bootError = 'server_unavailable';
					return;
				}

				const currentUser = get(user);
				if (currentUser) {
					setLocale(currentUser.language);
					syncThemeFromUser(currentUser.theme);
					void listCurrencies().catch(() => {});
					if (currentUser.is_admin) {
						void checkForVersionUpdate().then((update) => {
							if (update) pendingUpdate = update;
						});
					}
				}
			}

			const currentUser = get(user);
			if (currentUser && (currentPath === '/login' || currentPath === '/register')) {
				const next =
					currentPath === '/login'
						? parsePostLoginPath($page.url.searchParams.get(LOGIN_NEXT_PARAM), '/')
						: '/';
				await goReady(next);
				return;
			}
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) {
				await goReady(loginHrefFor(currentPath, currentSearch));
				return;
			}
			if (currentPath !== '/setup' && currentPath !== '/login' && currentPath !== '/register') {
				ready = true;
				bootError = 'server_unavailable';
				return;
			}
		} finally {
			bootstrapDone = true;
		}
		ready = true;
	}

	onMount(() => {
		registerServiceWorker();
		if (get(user) !== null && hasRecentSession()) {
			ready = true;
		}
		void bootstrap();
	});

	async function handleLogout() {
		await logout();
		await goto(resolve('/login'));
	}
</script>

{#if bootError}
	<div class="flex min-h-screen flex-col items-center justify-center gap-4 px-6 text-center">
		<p style:color="var(--text-muted)">{$_('common.server_unavailable')}</p>
		<button type="button" class="btn-primary" onclick={() => void bootstrap()}>
			{$_('common.retry')}
		</button>
	</div>
{:else if !ready}
	<div class="flex min-h-screen items-center justify-center">
		<div class="flex items-center gap-3" style:color="var(--text-muted)">
			<span
				class="inline-block h-5 w-5 animate-spin rounded-full border-2 border-t-transparent"
				style:border-color="var(--primary)"
			></span>
			{$_('common.loading')}
		</div>
	</div>
{:else if isSetup || path === '/login' || path === '/register'}
	{@render children()}
{:else}
	<div class="min-h-screen">
		{#if navOpen}
			<button
				type="button"
				class="nav-mobile-backdrop fixed inset-0 z-40 sm:hidden"
				aria-label={$_('common.close')}
				onclick={closeNav}
			></button>
		{/if}
		<header
			bind:this={headerEl}
			class="app-header sticky top-0 z-50 border-b px-4 py-3 backdrop-blur-sm sm:px-6 sm:py-4"
			style:border-color="var(--border)"
			style:background-color="color-mix(in srgb, var(--bg-elevated) 85%, transparent)"
		>
			<div class="mx-auto flex max-w-5xl items-center justify-between gap-2">
				<a
					href={resolve('/')}
					class="flex min-w-0 items-center gap-2 text-lg font-semibold tracking-tight"
				>
					<AppIcon size={32} />
					<span class="truncate">{$_('app.title')}</span>
				</a>
				{#if $user}
					<div class="flex shrink-0 items-center gap-1">
						<div class="sm:hidden">
							<button
								type="button"
								class="btn-icon btn-ghost btn-nav"
								aria-expanded={navOpen}
								aria-haspopup="true"
								onclick={() => (navOpen = !navOpen)}
							>
								<span class="sr-only">{$_('nav.menu')}</span>
								<svg
									aria-hidden="true"
									class="h-5 w-5"
									viewBox="0 0 24 24"
									fill="none"
									stroke="currentColor"
									stroke-width="2"
								>
									<path d="M4 7h16M4 12h16M4 17h16" />
								</svg>
							</button>
						</div>
						<nav class="hidden items-center gap-2 sm:flex">
							{#each flatNavItems as item (item.labelKey)}
								{#if !item.mobileOnly}
									<a
										href={item.href}
										class={navLinkClass(isNavItemActive(item), 'btn-ghost btn-nav')}
										aria-current={isNavItemActive(item) ? 'page' : undefined}
									>
										{$_(item.labelKey)}
									</a>
								{/if}
							{/each}
							<NavDropdown
								labelKey="nav.other"
								items={otherNavItems}
								isGroupActive={isOtherGroupActive}
								triggerBadge={inboxCount > 0 ? inboxCount : undefined}
								itemBadge={otherNavItemBadge}
							/>
							<NavDropdown
								labelKey="nav.settings"
								items={settingsNavItems}
								isGroupActive={isSettingsGroupActive}
							/>
							{#if $user?.is_admin}
								<NavDropdown
									labelKey="nav.admin"
									items={adminNavItems}
									isGroupActive={isAdminGroupActive}
								/>
							{/if}
						</nav>
						<IconButton
							icon="logout"
							label={$_('nav.logout')}
							class="btn-nav"
							onclick={handleLogout}
						/>
					</div>
				{/if}
			</div>
			{#if navOpen}
				<div class="popover-panel nav-mobile-panel p-2 sm:hidden" role="menu">
					{#if mobileNavView === 'root'}
						{#each flatNavItems as item (item.labelKey)}
							<a
								href={item.href}
								class={navLinkClass(isNavItemActive(item), 'nav-mobile-link')}
								aria-current={isNavItemActive(item) ? 'page' : undefined}
								role="menuitem"
								onclick={closeNav}
							>
								{$_(item.labelKey)}
							</a>
						{/each}
						<button
							type="button"
							class={navLinkClass(isOtherGroupActive(path), 'nav-mobile-link nav-mobile-drill')}
							role="menuitem"
							onclick={() => (mobileNavView = 'other')}
						>
							<span class="flex flex-1 items-center justify-between gap-2">
								<span>{$_('nav.other')}</span>
								{#if inboxCount > 0}
									<span class="nav-badge" aria-label={String(inboxCount)}>{inboxCount}</span>
								{/if}
							</span>
							<svg
								aria-hidden="true"
								class="nav-mobile-chevron"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
							>
								<path d="m9 6 6 6-6 6" />
							</svg>
						</button>
						<button
							type="button"
							class={navLinkClass(isSettingsGroupActive(path), 'nav-mobile-link nav-mobile-drill')}
							role="menuitem"
							onclick={() => (mobileNavView = 'settings')}
						>
							<span>{$_('nav.settings')}</span>
							<svg
								aria-hidden="true"
								class="nav-mobile-chevron"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
							>
								<path d="m9 6 6 6-6 6" />
							</svg>
						</button>
						{#if $user?.is_admin}
							<button
								type="button"
								class={navLinkClass(isAdminGroupActive(path), 'nav-mobile-link nav-mobile-drill')}
								role="menuitem"
								onclick={() => (mobileNavView = 'admin')}
							>
								<span>{$_('nav.admin')}</span>
								<svg
									aria-hidden="true"
									class="nav-mobile-chevron"
									viewBox="0 0 24 24"
									fill="none"
									stroke="currentColor"
									stroke-width="2"
								>
									<path d="m9 6 6 6-6 6" />
								</svg>
							</button>
						{/if}
					{:else}
						<button
							type="button"
							class="nav-mobile-link nav-mobile-back"
							onclick={() => (mobileNavView = 'root')}
						>
							<svg
								aria-hidden="true"
								class="nav-mobile-chevron"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								stroke-width="2"
							>
								<path d="m15 6-6 6 6 6" />
							</svg>
							<span>{$_('nav.back')}</span>
						</button>
						<p class="nav-mobile-submenu-title">
							{mobileSubmenuTitle()}
						</p>
						{#each mobileSubmenuItems() as item (item.path)}
							{@const badge =
								mobileNavView === 'other' ? otherNavItemBadge(item.labelKey) : undefined}
							<a
								href={resolve(item.path as '/')}
								class={navLinkClass(isDropdownItemActive(item), 'nav-mobile-link')}
								aria-current={isDropdownItemActive(item) ? 'page' : undefined}
								role="menuitem"
								onclick={closeNav}
							>
								{#if badge}
									<span class="flex w-full items-center justify-between gap-2">
										<span>{$_(item.labelKey)}</span>
										<span class="nav-badge" aria-label={String(badge)}>{badge}</span>
									</span>
								{:else}
									{$_(item.labelKey)}
								{/if}
							</a>
						{/each}
					{/if}
				</div>
			{/if}
		</header>
		<main class="mx-auto max-w-5xl px-4 py-6 sm:px-6 sm:py-8">
			<AdminPasswordResetBanner />
			<AdminPendingUsersBanner />
			{@render children()}
		</main>
	</div>
{/if}

<ConfirmDialog />
<PromptDialog />
<WalletTransferConfirmDialog />
{#if pendingUpdate && $user?.is_admin}
	<UpdateAvailableModal update={pendingUpdate} onclose={() => (pendingUpdate = null)} />
{/if}
<ToastContainer />
