<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { _ } from 'svelte-i18n';
	import { tr } from '$lib/i18n';
	import {
		getBudgetSummary,
		getDashboard,
		listTransactionTemplates,
		listTransactions,
		type BudgetSummaryItem,
		type CatalogScope,
		type Dashboard,
		type Transaction,
		type TransactionTemplate
	} from '$lib/api/client';
	import {
		HOME_PAST_TRANSACTIONS_PATH,
		HOME_PLANNED_TRANSACTIONS_PATH
	} from '$lib/api/transactions-path';
	import { deleteTransaction, deleteTransfer } from '$lib/offline/transactions-api';
	import {
		mergeOutboxTransactions,
		refreshMergeMeta,
		mergeWalletsFallback
	} from '$lib/offline/merge';
	import { applyOutboxToDashboard } from '$lib/offline/local-state';
	import { outboxTick } from '$lib/offline/store';
	import {
		dataRefreshTick,
		localDataTick,
		scheduleSyncOutbox,
		shouldSuppressHomeDataRefresh
	} from '$lib/offline/sync';
	import {
		dashboardSnapshotSeq,
		readRefCache,
		refCacheReady,
		refCacheUpdate
	} from '$lib/offline/ref-cache';
	import { refCachePathMatches } from '$lib/offline/ref-cache-watch';
	import { assignIfChanged } from '$lib/state-utils';
	import { getOutboxEntries } from '$lib/offline/store';
	import { featureFlags, isFeatureEnabled } from '$lib/features';
	import WalletIcon from '$lib/components/WalletIcon.svelte';
	import EmptyStateCard from '$lib/components/EmptyStateCard.svelte';
	import NewTransactionButtons from '$lib/components/NewTransactionButtons.svelte';
	import TransactionList from '$lib/components/TransactionList.svelte';
	import {
		walletNewPath,
		transactionEditPath,
		transactionNewPath,
		receiptAttachPath,
		receiptImportPath,
		transferEditPath,
		transferNewPath
	} from '$lib/android/form-routes';
	import { isReceiptScannerEnabled } from '$lib/receipt/receipt-module';
	import MoneyDisplay from '$lib/components/MoneyDisplay.svelte';
	import { confirm } from '$lib/confirm';
	import { budgetStatusLine } from '$lib/budget-display';
	import { dedupeTransferLegs } from '$lib/transaction-display';
	import { fromCents } from '$lib/money';
	import { saveTransactionAsTemplate } from '$lib/save-transaction-template';
	import { toast } from '$lib/toast';
	import { user } from '$lib/stores/auth';
	import { resolveAutoTopupSourceName } from '$lib/wallets/auto-topup';
	import {
		groupWalletsForDisplay,
		groupWalletsByOwnership,
		walletGroupKind,
		walletOwnershipLabelKey
	} from '$lib/wallets/group-by-type';
	import { familyMe, familyMeLoaded, inFamily } from '$lib/family/membership';
	import FamilyBadge from '$lib/components/FamilyBadge.svelte';
	import CatalogScopeTabs from '$lib/components/CatalogScopeTabs.svelte';
	import {
		catalogScopeQuery,
		dashboardRefPath,
		readStoredCatalogScope,
		writeStoredCatalogScope
	} from '$lib/family/catalog-scope';
	import { ownFundsTotalsByCurrency, sortRowsByProfileCurrency } from '$lib/currency';
	import { aggregateForecastLabelFlags, forecastWithLabelKey } from '$lib/forecast-label';
	import WalletGroupPanel from '$lib/components/WalletGroupPanel.svelte';
	import CollapsibleSection from '$lib/components/CollapsibleSection.svelte';
	import PageLoadGate from '$lib/components/PageLoadGate.svelte';
	import { pullFromServer } from '$lib/offline/sync';
	import PullToRefresh from '$lib/components/PullToRefresh.svelte';
	import {
		applyCachedDashboardSnapshot,
		hasHomeDashboardSnapshot,
		homeDashboardGateMessage,
		homeNeedsForegroundLoad,
		homeRecentSection,
		reportHomeListLoadFailure
	} from '$lib/home-snapshot';
	import {
		countInterceptDrafts,
		getCurrentInterceptSettings,
		interceptDraftsTick,
		processPendingBankNotifications
	} from '$lib/android/notification-intercept';
	import { requireOnline } from '$lib/offline/require-online';

	const PAST_TX_PATH = HOME_PAST_TRANSACTIONS_PATH;
	const PLANNED_TX_PATH = HOME_PLANNED_TRANSACTIONS_PATH;
	const BUDGET_PATH = '/api/v2/budgets/summary';
	const TEMPLATES_PATH = '/api/v2/transaction-templates';
	const HOME_TEMPLATE_LIMIT = 12;

	const initialCatalogScope = readStoredCatalogScope();
	let catalogScope = $state<CatalogScope>(initialCatalogScope);
	const DASHBOARD_PATH = $derived(dashboardRefPath(catalogScope));
	let dashBase = $state<Dashboard | null>(
		readRefCache<Dashboard>(dashboardRefPath(initialCatalogScope))
	);
	let loading = $state(!refCacheReady(dashboardRefPath(initialCatalogScope)));
	let loadError = $state<string | null>(null);
	let catalogLoadGen = 0;

	const txLimit = 10;
	const pastCached = readRefCache<{ data: Transaction[]; meta: { total: number } }>(PAST_TX_PATH);
	let serverPastTx = $state<Transaction[]>(pastCached?.data ?? []);
	let pastTotal = $state(pastCached?.meta.total ?? 0);
	let pastLoading = $state(!refCacheReady(PAST_TX_PATH));
	const plannedCached = readRefCache<{ data: Transaction[]; meta: { total: number } }>(
		PLANNED_TX_PATH
	);
	let serverPlannedTx = $state<Transaction[]>(plannedCached?.data ?? []);
	let plannedTotal = $state(plannedCached?.meta.total ?? 0);
	let plannedLoading = $state(!refCacheReady(PLANNED_TX_PATH));
	const budgetCached = readRefCache<{ items: BudgetSummaryItem[] }>(BUDGET_PATH);
	let budgetItems = $state<BudgetSummaryItem[]>(budgetCached?.items ?? []);
	const templatesCached = readRefCache<TransactionTemplate[]>(TEMPLATES_PATH);
	let templates = $state<TransactionTemplate[]>(templatesCached ?? []);
	const homeTemplates = $derived(templates.slice(0, HOME_TEMPLATE_LIMIT));

	const tz = $derived($user?.timezone ?? 'Europe/Moscow');
	const bankDraftCount = $derived.by(() => {
		void $interceptDraftsTick;
		void $user?.id;
		if (!getCurrentInterceptSettings().enabled) return 0;
		return countInterceptDrafts($user?.id);
	});

	const dash = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		if (!dashBase) return null;
		if (getOutboxEntries().length === 0) return dashBase;
		return applyOutboxToDashboard(dashBase, tz);
	});
	const pastTx = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		if (getOutboxEntries().length === 0) return serverPastTx;
		return mergeOutboxTransactions(serverPastTx);
	});
	const plannedTx = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		if (getOutboxEntries().length === 0) return serverPlannedTx;
		return mergeOutboxTransactions(serverPlannedTx);
	});
	const pastVisible = $derived(dedupeTransferLegs(pastTx));
	const plannedVisible = $derived(dedupeTransferLegs(plannedTx));
	const txSiblings = $derived([...pastTx, ...plannedTx]);
	const hasCreditCards = $derived(
		dash != null &&
			(dash.credit_cards_summary != null || (dash.credit_cards_by_currency?.length ?? 0) > 0)
	);
	const hasDeposits = $derived(dash != null && dash.deposits_summary != null);
	const depositGoals = $derived(
		(dash?.wallets ?? []).filter((w) => w.type === 'deposit' && w.deposit?.target_amount)
	);
	const hasDebts = $derived(
		dash != null &&
			(dash.debts_summary.i_owe > 0 ||
				dash.debts_summary.owed_to_me > 0 ||
				(dash.debts_summary.by_currency ?? []).some((row) => row.i_owe > 0 || row.owed_to_me > 0))
	);
	const currency = $derived($user?.currency ?? 'RUB');
	const totalsByCurrency = $derived(ownFundsTotalsByCurrency(dash?.wallets, currency));
	const creditCardsByCurrency = $derived(
		sortRowsByProfileCurrency(dash?.credit_cards_by_currency ?? [], currency)
	);
	const debtsByCurrency = $derived(
		sortRowsByProfileCurrency(dash?.debts_summary.by_currency ?? [], currency)
	);
	const walletGroups = $derived(dash ? groupWalletsForDisplay(dash.wallets) : []);
	const walletSections = $derived(groupWalletsByOwnership(walletGroups));
	const showOwnershipHeadings = $derived(
		walletGroups.some((group) => group.ownership === 'family')
	);
	const recentSection = $derived(
		homeRecentSection({
			pastLoading,
			plannedLoading,
			pastTotal,
			plannedTotal,
			pastVisibleCount: pastVisible.length,
			plannedVisibleCount: plannedVisible.length
		})
	);
	const ownForecastFlags = $derived(
		dash ? aggregateForecastLabelFlags(dash.wallets.filter((a) => a.type !== 'credit_card')) : {}
	);
	const creditForecastFlags = $derived(
		dash ? aggregateForecastLabelFlags(dash.wallets.filter((a) => a.type === 'credit_card')) : {}
	);
	const categoryBudgets = $derived(
		[...budgetItems].filter((b) => b.scope !== 'all_expense').sort((a, b) => b.percent - a.percent)
	);
	const allExpenseBudget = $derived(budgetItems.find((b) => b.scope === 'all_expense'));
	const receiptScannerActive = $derived(isReceiptScannerEnabled($featureFlags));

	function budgetProgressClass(status: string) {
		if (status === 'exceeded') return 'bg-red-500';
		if (status === 'warning') return 'bg-amber-500';
		return 'bg-emerald-500';
	}

	let backgroundLoadTimer: ReturnType<typeof setTimeout> | null = null;

	function scheduleBackgroundLoadAll() {
		if (backgroundLoadTimer !== null) clearTimeout(backgroundLoadTimer);
		backgroundLoadTimer = setTimeout(() => {
			backgroundLoadTimer = null;
			// Warm may still be writing when dataRefreshTick fires mid-sync — retry shortly.
			if (shouldSuppressHomeDataRefresh()) {
				scheduleBackgroundLoadAll();
				return;
			}
			void loadAll({ background: true });
		}, 1500);
	}

	onMount(() => {
		if (
			homeNeedsForegroundLoad(dashBase, catalogScope) ||
			!refCacheReady(PAST_TX_PATH) ||
			!refCacheReady(PLANNED_TX_PATH)
		) {
			void loadAll();
		} else {
			// Snapshot is enough for the summary. Lists may still be cold — refresh in the
			// background, same as when every home key is already warm.
			loading = false;
			scheduleBackgroundLoadAll();
		}
		setTimeout(() => void processPendingBankNotifications(), 3000);
	});

	$effect(() => {
		const tick = $dataRefreshTick;
		if (tick === 0) return;
		scheduleBackgroundLoadAll();
	});

	$effect(() => {
		const seq = $dashboardSnapshotSeq;
		const scope = catalogScope;
		if (seq === 0) return;
		const next = applyCachedDashboardSnapshot({ dashBase, loadError, loading }, scope);
		if (next.dashBase !== dashBase) dashBase = next.dashBase;
		if (next.loadError !== loadError) loadError = next.loadError;
		if (next.loading !== loading) loading = next.loading;
	});

	$effect(() => {
		const update = $refCacheUpdate;
		if (!update) return;
		if (update.path === DASHBOARD_PATH) {
			const next = applyCachedDashboardSnapshot({ dashBase, loadError, loading }, catalogScope);
			if (next.dashBase !== dashBase) dashBase = next.dashBase;
			if (next.loadError !== loadError) loadError = next.loadError;
			if (next.loading !== loading) loading = next.loading;
		}
		if (!dashBase) return;
		const paths = [DASHBOARD_PATH, PAST_TX_PATH, PLANNED_TX_PATH, BUDGET_PATH, TEMPLATES_PATH];
		if (paths.some((p) => refCachePathMatches(update.path, p))) {
			scheduleBackgroundLoadAll();
		}
	});

	async function loadDashboard(opts: { background?: boolean; gen?: number } = {}) {
		const scope = catalogScope;
		const gen = opts.gen;
		if (!opts.background && !hasHomeDashboardSnapshot(dashBase, scope)) loading = true;
		try {
			const next = await getDashboard(scope);
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			dashBase = opts.background ? assignIfChanged(dashBase, next) : next;
			if (dashBase) mergeWalletsFallback(dashBase.wallets);
			loadError = null;
		} catch (err) {
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			loadError = homeDashboardGateMessage(err, dashBase);
		} finally {
			if (gen === undefined || gen === catalogLoadGen) loading = false;
		}
	}

	function homeTxParams(kind: 'manual' | 'future'): Record<string, string> {
		const params: Record<string, string> = {
			kind,
			sort: 'date_desc',
			page: '1',
			limit: String(txLimit)
		};
		const scope = catalogScopeQuery(catalogScope);
		if (scope) params.scope = scope;
		return params;
	}

	function preferredFamilyWalletId(): string | undefined {
		if (catalogScope !== 'family') return undefined;
		return dash?.wallets.find((acc) => acc.scope === 'family')?.id;
	}

	async function loadPastTx(opts: { background?: boolean; gen?: number } = {}) {
		const scope = catalogScope;
		const gen = opts.gen;
		if (!opts.background && !refCacheReady(PAST_TX_PATH)) pastLoading = true;
		try {
			const res = await listTransactions(homeTxParams('manual'));
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			const nextData = res.data;
			serverPastTx = opts.background ? assignIfChanged(serverPastTx, nextData) : nextData;
			pastTotal = opts.background ? assignIfChanged(pastTotal, res.meta.total) : res.meta.total;
		} catch (err) {
			if (gen !== undefined && gen !== catalogLoadGen) return;
			reportHomeListLoadFailure(err);
		} finally {
			if (gen === undefined || gen === catalogLoadGen) pastLoading = false;
		}
	}

	async function loadPlannedTx(opts: { background?: boolean; gen?: number } = {}) {
		const scope = catalogScope;
		const gen = opts.gen;
		if (!opts.background && !refCacheReady(PLANNED_TX_PATH)) plannedLoading = true;
		try {
			const res = await listTransactions(homeTxParams('future'));
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			const nextData = res.data;
			serverPlannedTx = opts.background ? assignIfChanged(serverPlannedTx, nextData) : nextData;
			plannedTotal = opts.background
				? assignIfChanged(plannedTotal, res.meta.total)
				: res.meta.total;
		} catch (err) {
			if (gen !== undefined && gen !== catalogLoadGen) return;
			reportHomeListLoadFailure(err);
		} finally {
			if (gen === undefined || gen === catalogLoadGen) plannedLoading = false;
		}
	}

	async function loadBudget(opts: { background?: boolean; gen?: number } = {}) {
		if (!isFeatureEnabled('budget')) {
			budgetItems = [];
			return;
		}
		const scope = catalogScope;
		const gen = opts.gen;
		try {
			const res = await getBudgetSummary(undefined, undefined, scope);
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			const next = res.items;
			budgetItems = opts.background ? assignIfChanged(budgetItems, next) : next;
		} catch {
			if (!opts.background && (gen === undefined || gen === catalogLoadGen)) budgetItems = [];
		}
	}

	async function loadTemplates(opts: { background?: boolean } = {}) {
		if (!isFeatureEnabled('transaction_templates')) {
			templates = [];
			return;
		}
		try {
			const next = await listTransactionTemplates();
			templates = opts.background ? assignIfChanged(templates, next) : next;
		} catch {
			if (!opts.background) templates = [];
		}
	}

	async function loadAll(opts: { background?: boolean } = {}) {
		const background = opts.background === true || hasHomeDashboardSnapshot(dashBase, catalogScope);
		const run = { background, gen: catalogLoadGen };
		await refreshMergeMeta().catch(() => undefined);
		await loadDashboard(run);
		await Promise.all([loadPastTx(run), loadPlannedTx(run), loadBudget(run), loadTemplates(run)]);
		if (!background) scheduleSyncOutbox();
	}

	function applyTemplate(tpl: TransactionTemplate) {
		if (tpl.type === 'transfer') {
			void goto(resolve(transferNewPath({ templateId: tpl.id, from: '/' })));
			return;
		}
		void goto(
			resolve(
				transactionNewPath({
					type: tpl.type === 'income' ? 'income' : 'expense',
					templateId: tpl.id,
					from: '/'
				})
			)
		);
	}

	function openNewTransaction(type: 'expense' | 'income') {
		void goto(
			resolve(transactionNewPath({ type, from: '/', walletId: preferredFamilyWalletId() }))
		);
	}

	function openEdit(tx: Transaction) {
		if (tx.credit_payment_linked) return;
		if (tx.type === 'transfer' && tx.transfer_group_id) {
			void goto(resolve(transferEditPath(tx.transfer_group_id, '/')));
			return;
		}
		void goto(resolve(transactionEditPath(tx.id, '/')));
	}

	function openRepeat(tx: Transaction) {
		if (tx.credit_payment_linked) return;
		if (tx.type === 'transfer' && tx.transfer_group_id) {
			void goto(resolve(transferNewPath({ repeatId: tx.id, from: '/' })));
			return;
		}
		void goto(
			resolve(
				transactionNewPath({
					type: tx.type === 'income' ? 'income' : 'expense',
					repeatId: tx.id,
					from: '/'
				})
			)
		);
	}

	async function saveAsTemplate(tx: Transaction) {
		const ok = await saveTransactionAsTemplate(tx);
		if (ok) await loadTemplates({ background: true });
	}

	function openMakeRecurring(tx: Transaction) {
		void goto(resolve(`/recurring-operations?from_tx=${encodeURIComponent(tx.id)}`));
	}

	function openMakeSubscription(tx: Transaction) {
		void goto(
			resolve(
				`/subscriptions/new?from_tx=${encodeURIComponent(tx.id)}&from=${encodeURIComponent('/')}`
			)
		);
	}

	function openAttachSubscription(tx: Transaction) {
		void goto(resolve(`/subscriptions?attach_tx=${encodeURIComponent(tx.id)}`));
	}

	function openAttachCredit(tx: Transaction) {
		void goto(resolve(`/credits?attach_tx=${encodeURIComponent(tx.id)}`));
	}

	function openAttachReceipt(tx: Transaction) {
		if (!requireOnline()) return;
		void goto(resolve(receiptAttachPath(tx.id, '/')));
	}

	function openReceiptImport() {
		if (!requireOnline()) return;
		void goto(resolve(receiptImportPath({ from: '/' })));
	}

	function onReceiptChanged() {
		void loadAll({ background: true });
	}

	async function removeTx(tx: Transaction) {
		const msg =
			tx.type === 'transfer' && tx.transfer_group_id
				? $_('transactions.confirm.deleteTransfer')
				: $_('transactions.confirm.delete');
		const ok = await confirm({ message: msg, confirmLabel: $_('common.delete'), danger: true });
		if (!ok) return;
		try {
			if (tx.type === 'transfer' && tx.transfer_group_id) {
				await deleteTransfer(tx.transfer_group_id);
			} else {
				await deleteTransaction(tx.id);
			}
			toast($_('common.deleted'));
		} catch (err) {
			toast.fromError(err);
		}
	}

	function selectCatalogScope(next: CatalogScope | 'personal' | 'family') {
		const scope: CatalogScope =
			next === 'personal' || next === 'family' || next === 'all' ? next : 'all';
		catalogScope = scope;
		writeStoredCatalogScope(scope);
		const cached = readRefCache<Dashboard>(dashboardRefPath(scope));
		if (cached) dashBase = cached;
		const gen = ++catalogLoadGen;
		void loadDashboard({ gen });
		void loadBudget({ gen });
		void loadPastTx({ gen });
		void loadPlannedTx({ gen });
	}

	// Left / kicked from the group: tabs are hidden, so fall back to «Все».
	$effect(() => {
		if ($familyMeLoaded && !inFamily($familyMe) && catalogScope !== 'all') {
			untrack(() => selectCatalogScope('all'));
		}
	});
</script>

<svelte:head>
	<title>{$_('dashboard.title')} — {$_('app.title')}</title>
</svelte:head>

<PullToRefresh
	onRefresh={async () => {
		// Same as drawer «Синхронизировать»: outbox, forced warm (incl. family membership).
		await pullFromServer();
		await loadAll({ background: true });
	}}
>
	<div class="space-y-6">
		{#if (dash?.inbox_count ?? 0) > 0}
			<div class="card flex flex-wrap items-center justify-between gap-3">
				<div>
					<p class="font-medium">{$_('inbox.title')}</p>
					<p class="text-sm" style:color="var(--text-muted)">
						{$_('inbox.homeHint', { values: { count: String(dash?.inbox_count ?? 0) } })}
					</p>
				</div>
				<a href={resolve('/transactions/inbox')} class="btn-primary shrink-0">
					{$_('inbox.open')}
				</a>
			</div>
		{/if}
		<div class="flex flex-wrap items-center justify-between gap-3">
			<div class="space-y-2">
				<h1 class="text-2xl font-semibold">{$_('dashboard.title')}</h1>
				<CatalogScopeTabs value={catalogScope} onchange={selectCatalogScope} />
			</div>
			<div class="flex shrink-0 items-center gap-1">
				{#if dash?.wallets.length === 0}
					<a
						href={resolve(walletNewPath('/'))}
						class="btn-primary hidden sm:inline-flex min-h-11 items-center"
					>
						{$_('wallets.new')}
					</a>
				{/if}
				<NewTransactionButtons
					onincome={() => openNewTransaction('income')}
					onexpense={() => openNewTransaction('expense')}
					onreceipt={receiptScannerActive ? openReceiptImport : undefined}
					ontransfer={() =>
						void goto(
							resolve(transferNewPath({ from: '/', walletId: preferredFamilyWalletId() }))
						)}
				/>
			</div>
		</div>

		{#if bankDraftCount > 0}
			<a
				href={resolve('/settings/bank-notifications/drafts')}
				class="card flex items-center justify-between gap-3 transition hover:opacity-90"
				style:border-color="var(--primary)"
			>
				<div class="min-w-0">
					<p class="font-medium">
						{$_('bankNotifications.drafts.homeBanner', { values: { n: bankDraftCount } })}
					</p>
					<p class="text-sm" style:color="var(--text-muted)">
						{$_('bankNotifications.drafts.homeBannerHint')}
					</p>
				</div>
				<span class="text-sm font-semibold" style:color="var(--primary)">→</span>
			</a>
		{/if}

		{#snippet budgetCategoryList()}
			<ul class="space-y-1.5">
				{#each categoryBudgets as item (item.id)}
					<li>
						<div class="flex items-center justify-between gap-2 text-xs">
							<span class="truncate">{item.name}</span>
							<span class="shrink-0 tabular-nums" style:color="var(--text-muted)">
								{item.percent}%
							</span>
						</div>
						<div
							class="mt-0.5 h-1 overflow-hidden rounded-full"
							style:background-color="color-mix(in srgb, var(--border) 80%, transparent)"
						>
							<div
								class="h-full {budgetProgressClass(item.status)}"
								style="width: {Math.min(item.percent, 100)}%"
							></div>
						</div>
					</li>
				{/each}
			</ul>
		{/snippet}

		{#snippet totalsBlock()}
			{#each totalsByCurrency as row (row.currency)}
				<div class="card flex h-full flex-col">
					<p class="text-sm" style:color="var(--text-muted)">
						{$_('dashboard.totalsByCurrency')} · {row.currency}
					</p>
					<p class="text-3xl font-semibold tabular-nums">
						<MoneyDisplay cents={row.total_balance} currency={row.currency} class="" />
					</p>
					{#if row.total_forecast !== row.total_balance}
						<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
							{$_(forecastWithLabelKey(ownForecastFlags))}:
							<MoneyDisplay cents={row.total_forecast} currency={row.currency} class="" />
						</p>
					{/if}
				</div>
			{:else}
				<div class="card flex h-full flex-col">
					<p class="text-sm" style:color="var(--text-muted)">{$_('dashboard.totalsByCurrency')}</p>
					<p class="text-3xl font-semibold tabular-nums">
						<MoneyDisplay cents={0} {currency} class="" />
					</p>
				</div>
			{/each}
		{/snippet}

		{#snippet budgetWidget()}
			{#if budgetItems.length > 0}
				<CollapsibleSection label={$_('budget.widget.title')}>
					<div class="card space-y-3">
						{#if allExpenseBudget}
							<div>
								<div class="flex items-baseline justify-between gap-2">
									<span class="truncate text-sm font-medium">{allExpenseBudget.name}</span>
									<span class="shrink-0 text-xs" style:color="var(--text-muted)">
										<MoneyDisplay value={allExpenseBudget.spent_display} class="" />
										/
										<MoneyDisplay value={allExpenseBudget.planned_display} class="" />
									</span>
								</div>
								<div
									class="mt-1.5 h-1.5 overflow-hidden rounded-full"
									style:background-color="color-mix(in srgb, var(--border) 80%, transparent)"
								>
									<div
										class="h-full transition-all {budgetProgressClass(allExpenseBudget.status)}"
										style="width: {Math.min(allExpenseBudget.percent, 100)}%"
									></div>
								</div>
								<p class="mt-1 text-xs tabular-nums" style:color="var(--text-muted)">
									{budgetStatusLine(allExpenseBudget)}
								</p>
							</div>
						{/if}
						{#if categoryBudgets.length > 0}
							{#if allExpenseBudget}
								<details class="border-t pt-2" style:border-color="var(--border)">
									<summary
										class="cursor-pointer list-none text-xs font-medium select-none [&::-webkit-details-marker]:hidden"
										style:color="var(--text-muted)"
									>
										{tr('budget.widget.categories', {
											values: { count: String(categoryBudgets.length) }
										})}
									</summary>
									<div class="mt-2">
										{@render budgetCategoryList()}
									</div>
								</details>
							{:else}
								{@render budgetCategoryList()}
							{/if}
						{/if}
						<a
							href={resolve('/budget')}
							class="inline-block text-xs hover:underline"
							style:color="var(--primary)"
						>
							{$_('budget.widget.more')} →
						</a>
					</div>
				</CollapsibleSection>
			{/if}
		{/snippet}

		<PageLoadGate
			loading={!dash && loading}
			error={dash ? null : loadError}
			onretry={() => void loadAll()}
			inline
		>
			{#if dash}
				{#if hasCreditCards || hasDeposits}
					<div class="space-y-4">
						<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
							{@render totalsBlock()}
							<div class="card">
								<p class="text-sm" style:color="var(--text-muted)">{$_('dashboard.creditCards')}</p>
								{#if creditCardsByCurrency.length > 0}
									<div class="mt-1 space-y-3">
										{#each creditCardsByCurrency as row (row.currency)}
											<div>
												<p class="text-3xl font-semibold tabular-nums">
													<MoneyDisplay
														value={row.total_balance_display}
														currency={row.currency}
														class=""
													/>
												</p>
												<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
													{$_('wallets.field.creditLimit')}:
													<MoneyDisplay
														value={row.total_limit_display}
														currency={row.currency}
														class=""
													/>
												</p>
											</div>
										{/each}
									</div>
								{:else if dash.credit_cards_summary}
									<p class="text-3xl font-semibold tabular-nums">
										<MoneyDisplay
											value={dash.credit_cards_summary.total_balance_display}
											{currency}
											class=""
										/>
									</p>
									<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
										{$_('wallets.field.creditLimit')}:
										<MoneyDisplay
											value={dash.credit_cards_summary.total_limit_display}
											{currency}
											class=""
										/>
									</p>
									{#if dash.credit_cards_summary.total_forecast !== dash.credit_cards_summary.total_balance}
										<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
											{$_(forecastWithLabelKey(creditForecastFlags))}:
											<MoneyDisplay
												value={dash.credit_cards_summary.total_forecast_display}
												{currency}
												class=""
											/>
										</p>
									{/if}
								{/if}
							</div>
						</div>
						{#if hasDeposits && dash.deposits_summary}
							<div class="card">
								<p class="text-sm" style:color="var(--text-muted)">{$_('dashboard.deposit')}</p>
								<p class="mt-1 text-3xl font-semibold tabular-nums">
									<MoneyDisplay
										value={dash.deposits_summary.total_balance_display}
										{currency}
										class=""
									/>
								</p>
							</div>
						{/if}
						<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
							<a href={resolve('/debts')} class="card block self-start transition hover:opacity-90">
								<p class="text-sm" style:color="var(--text-muted)">{$_('debts.title')}</p>
								<div class="mt-1 space-y-1">
									{#if hasDebts && debtsByCurrency.length > 1}
										{#each debtsByCurrency as row (row.currency)}
											{#if row.i_owe > 0}
												<p class="tabular-nums" style:color="var(--danger)">
													{$_('debts.summary.iOwe')}:
													<MoneyDisplay cents={row.i_owe} currency={row.currency} class="" />
												</p>
											{/if}
											{#if row.owed_to_me > 0}
												<p class="tabular-nums" style:color="var(--primary)">
													{$_('debts.summary.owedToMe')}:
													<MoneyDisplay cents={row.owed_to_me} currency={row.currency} class="" />
												</p>
											{/if}
										{/each}
									{:else if hasDebts}
										{#if dash.debts_summary.i_owe > 0}
											<p class="tabular-nums" style:color="var(--danger)">
												{$_('debts.summary.iOwe')}:
												<MoneyDisplay cents={dash.debts_summary.i_owe} {currency} class="" />
											</p>
										{/if}
										{#if dash.debts_summary.owed_to_me > 0}
											<p class="tabular-nums" style:color="var(--primary)">
												{$_('debts.summary.owedToMe')}:
												<MoneyDisplay cents={dash.debts_summary.owed_to_me} {currency} class="" />
											</p>
										{/if}
									{:else}
										<p class="text-3xl font-semibold tabular-nums" style:color="var(--primary)">
											{$_('debts.summary.none')}
										</p>
									{/if}
								</div>
							</a>
						</div>
					</div>
				{:else}
					<div class="grid grid-cols-1 gap-4 sm:grid-cols-2 sm:items-stretch">
						{@render totalsBlock()}
						<a
							href={resolve('/debts')}
							class="card flex h-full flex-col transition hover:opacity-90"
						>
							<p class="text-sm" style:color="var(--text-muted)">{$_('debts.title')}</p>
							<div class="mt-1 space-y-1">
								{#if hasDebts && debtsByCurrency.length > 1}
									{#each debtsByCurrency as row (row.currency)}
										{#if row.i_owe > 0}
											<p class="tabular-nums" style:color="var(--danger)">
												{$_('debts.summary.iOwe')}:
												<MoneyDisplay cents={row.i_owe} currency={row.currency} class="" />
											</p>
										{/if}
										{#if row.owed_to_me > 0}
											<p class="tabular-nums" style:color="var(--primary)">
												{$_('debts.summary.owedToMe')}:
												<MoneyDisplay cents={row.owed_to_me} currency={row.currency} class="" />
											</p>
										{/if}
									{/each}
								{:else if hasDebts}
									{#if dash.debts_summary.i_owe > 0}
										<p class="tabular-nums" style:color="var(--danger)">
											{$_('debts.summary.iOwe')}:
											<MoneyDisplay cents={dash.debts_summary.i_owe} {currency} class="" />
										</p>
									{/if}
									{#if dash.debts_summary.owed_to_me > 0}
										<p class="tabular-nums" style:color="var(--primary)">
											{$_('debts.summary.owedToMe')}:
											<MoneyDisplay cents={dash.debts_summary.owed_to_me} {currency} class="" />
										</p>
									{/if}
								{:else}
									<p class="text-3xl font-semibold tabular-nums" style:color="var(--primary)">
										{$_('debts.summary.none')}
									</p>
								{/if}
							</div>
						</a>
					</div>
				{/if}

				<div class="space-y-6">
					{#if isFeatureEnabled('transaction_templates', $featureFlags) && homeTemplates.length > 0}
						<CollapsibleSection label={$_('templates.widget.title')} count={homeTemplates.length}>
							<div class="card list-divided overflow-hidden p-0 sm:p-0">
								{#each homeTemplates as tpl (tpl.id)}
									<button
										type="button"
										class="flex w-full items-center justify-between gap-2 px-4 py-2.5 text-left text-sm transition-colors hover:bg-[color-mix(in_srgb,var(--border)_30%,transparent)]"
										onclick={() => applyTemplate(tpl)}
									>
										<span class="min-w-0 truncate">{tpl.name}</span>
										<span class="shrink-0 tabular-nums" style:color="var(--text-muted)">
											{#if tpl.amount != null}
												{fromCents(tpl.amount)}
											{:else}
												—
											{/if}
										</span>
									</button>
								{/each}
							</div>
						</CollapsibleSection>
					{/if}

					{#if isFeatureEnabled('budget', $featureFlags)}
						{@render budgetWidget()}
					{/if}

					{#if isFeatureEnabled('savings_goals', $featureFlags) && depositGoals.length > 0}
						<CollapsibleSection label={$_('dashboard.depositGoals')}>
							<div class="card space-y-3">
								{#each depositGoals as goal (goal.id)}
									<a href={resolve(`/wallets/${goal.id}`)} class="block">
										<div class="flex items-baseline justify-between gap-2">
											<span class="truncate text-sm font-medium">{goal.name}</span>
											<span class="shrink-0 text-xs" style:color="var(--text-muted)">
												{Math.round(goal.deposit?.progress_percent ?? 0)}%
											</span>
										</div>
										<div
											class="mt-1.5 h-1.5 overflow-hidden rounded-full"
											style:background-color="color-mix(in srgb, var(--border) 80%, transparent)"
										>
											<div
												class="h-full"
												style:background-color="var(--primary)"
												style="width: {Math.min(goal.deposit?.progress_percent ?? 0, 100)}%"
											></div>
										</div>
									</a>
								{/each}
							</div>
						</CollapsibleSection>
					{/if}

					{#if dash.wallets.length === 0}
						<EmptyStateCard message={$_('dashboard.walletsEmpty')} />
					{:else}
						{#each walletSections as section (section.ownership)}
							<div class="space-y-6">
								{#if showOwnershipHeadings}
									<p
										class="mb-1 text-xs font-medium uppercase tracking-wide"
										style:color="var(--text-muted)"
									>
										{$_(walletOwnershipLabelKey(section.ownership, $familyMe.family?.kind))}
									</p>
								{/if}
								{#each section.groups as group (`${group.kind}`)}
									{@const kind = walletGroupKind(group.wallets)}
									<WalletGroupPanel {kind} count={group.wallets.length}>
										<div class="grid gap-4 sm:grid-cols-2">
											{#each group.wallets as acc (acc.id)}
												<a
													href={resolve(`/wallets/${acc.id}`)}
													class="card flex items-center gap-4 transition hover:opacity-90"
												>
													<WalletIcon type={acc.type} bankIcon={acc.bank_icon} size={48} />
													<div class="min-w-0 flex-1">
														<p class="truncate font-medium">
															{acc.name}
															{#if acc.scope === 'family'}
																<FamilyBadge compact />
															{/if}
														</p>
														<p class="mt-1 text-xl font-semibold tabular-nums">
															<MoneyDisplay
																value={acc.balance_display}
																currency={acc.currency}
																class=""
															/>
														</p>
														{#if acc.credit_limit_display}
															<p
																class="mt-0.5 text-sm tabular-nums"
																style:color="var(--text-muted)"
															>
																{$_('wallets.field.creditLimit')}:
																<MoneyDisplay
																	value={acc.credit_limit_display}
																	currency={acc.currency}
																	class=""
																/>
															</p>
														{/if}
														{#if acc.type === 'bank' && isFeatureEnabled('balance_maintenance', $featureFlags)}
															{@const autoTopupSource = resolveAutoTopupSourceName(
																acc,
																dash.wallets
															)}
															{#if autoTopupSource}
																<p class="mt-1 text-sm" style:color="var(--text-muted)">
																	{$_('wallets.autoTopup.status', {
																		values: { source: autoTopupSource }
																	})}
																</p>
															{/if}
														{/if}
														{#if acc.forecast_balance !== acc.balance}
															<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
																{$_(forecastWithLabelKey(acc))}:
																<MoneyDisplay
																	value={acc.forecast_display}
																	currency={acc.currency}
																	class=""
																/>
															</p>
														{/if}
													</div>
												</a>
											{/each}
										</div>
									</WalletGroupPanel>
								{/each}
							</div>
						{/each}
					{/if}
				</div>

				<CollapsibleSection label={$_('dashboard.recent')} count={recentSection.count}>
					{#if recentSection.showLoading}
						<p style:color="var(--text-muted)">{$_('common.loading')}</p>
					{:else}
						<div class="card overflow-hidden">
							{#if recentSection.showEmpty}
								<p
									class="flex min-h-[7rem] items-center justify-center px-4 py-6 text-center text-sm"
									style:color="var(--text-muted)"
								>
									{$_('transactions.empty')}
								</p>
							{:else}
								{#if recentSection.showPlanned}
									<details
										class:border-b={recentSection.showPast}
										style:border-color="var(--border)"
									>
										<summary
											class="flex items-center justify-between gap-2 cursor-pointer list-none px-4 py-3 text-sm font-medium select-none [&::-webkit-details-marker]:hidden"
											><span
												>{$_('dashboard.group.planned')}
												<span class="ml-1 font-normal tabular-nums" style:color="var(--text-muted)">
													· {recentSection.plannedCount}
												</span></span
											>
											<svg
												class="spoiler-chevron"
												aria-hidden="true"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"><path d="m6 9 6 6 6-6" /></svg
											></summary
										>
										{#if plannedLoading}
											<p class="px-4 pb-4 text-sm" style:color="var(--text-muted)">
												{$_('common.loading')}
											</p>
										{:else}
											<div class="pb-4 md:overflow-x-auto">
												<TransactionList
													transactions={plannedVisible}
													siblings={txSiblings}
													{tz}
													emptyMessage={$_('transactions.empty')}
													showDescription
													showAmountSign
													showEdit
													showDelete
													onrepeat={openRepeat}
													onsaveAsTemplate={(tx) => void saveAsTemplate(tx)}
													onmakeRecurring={openMakeRecurring}
													onmakeSubscription={openMakeSubscription}
													onattachSubscription={openAttachSubscription}
													onattachCredit={openAttachCredit}
													onattachReceipt={openAttachReceipt}
													onreceiptChanged={onReceiptChanged}
													onedit={openEdit}
													ondelete={(tx) => void removeTx(tx)}
												/>
											</div>
										{/if}
									</details>
								{/if}

								{#if recentSection.showPast}
									<details open>
										<summary
											class="flex items-center justify-between gap-2 cursor-pointer list-none px-4 py-3 text-sm font-medium select-none [&::-webkit-details-marker]:hidden"
											><span
												>{$_('dashboard.group.past')}
												<span class="ml-1 font-normal tabular-nums" style:color="var(--text-muted)">
													· {recentSection.pastCount}
												</span></span
											>
											<svg
												class="spoiler-chevron"
												aria-hidden="true"
												viewBox="0 0 24 24"
												fill="none"
												stroke="currentColor"
												stroke-width="2"><path d="m6 9 6 6 6-6" /></svg
											></summary
										>
										{#if pastLoading}
											<p class="px-4 pb-4 text-sm" style:color="var(--text-muted)">
												{$_('common.loading')}
											</p>
										{:else}
											<div class="pb-4 md:overflow-x-auto">
												<TransactionList
													transactions={pastVisible}
													siblings={txSiblings}
													{tz}
													emptyMessage={$_('transactions.empty')}
													showDescription
													showAmountSign
													showEdit
													showDelete
													onrepeat={openRepeat}
													onsaveAsTemplate={(tx) => void saveAsTemplate(tx)}
													onmakeRecurring={openMakeRecurring}
													onmakeSubscription={openMakeSubscription}
													onattachSubscription={openAttachSubscription}
													onattachCredit={openAttachCredit}
													onattachReceipt={openAttachReceipt}
													onreceiptChanged={onReceiptChanged}
													onedit={openEdit}
													ondelete={(tx) => void removeTx(tx)}
												/>
											</div>
										{/if}
									</details>
								{/if}
							{/if}
							<div class="border-t px-4 py-3" style:border-color="var(--border)">
								<a href={resolve('/transactions')} class="btn-ghost">
									{$_('transactions.all')}
								</a>
							</div>
						</div>
					{/if}
				</CollapsibleSection>
			{/if}
		</PageLoadGate>
	</div>
</PullToRefresh>
