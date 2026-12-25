<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { _ } from 'svelte-i18n';
	import {
		deleteTransaction,
		getBudgetSummary,
		getDashboard,
		type CatalogScope,
		listWallets,
		listCategories,
		listMerchants,
		listTags,
		listTransactionTemplates,
		listTransactions,
		type BudgetSummaryItem,
		type Dashboard,
		type Transaction,
		type TransactionTemplate
	} from '$lib/api/client';
	import WalletIcon from '$lib/components/WalletIcon.svelte';
	import EmptyStateCard from '$lib/components/EmptyStateCard.svelte';
	import TransactionForm from '$lib/components/TransactionForm.svelte';
	import ReceiptImportForm from '$lib/components/ReceiptImportForm.svelte';
	import TransactionList from '$lib/components/TransactionList.svelte';
	import TransferForm from '$lib/components/TransferForm.svelte';
	import NewTransactionButtons from '$lib/components/NewTransactionButtons.svelte';
	import MoneyDisplay from '$lib/components/MoneyDisplay.svelte';
	import { confirm } from '$lib/confirm';
	import { dedupeTransferLegs } from '$lib/transaction-display';
	import {
		hasTemplatePrefillWarnings,
		templateToRepeatFrom
	} from '$lib/transaction-template-prefill';
	import { saveTransactionAsTemplate } from '$lib/save-transaction-template';
	import { fromCents } from '$lib/money';
	import { toast } from '$lib/toast';
	import { user } from '$lib/stores/auth';
	import { tr } from '$lib/i18n';
	import { budgetStatusLine } from '$lib/budget-display';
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
	import PullToRefresh from '$lib/components/PullToRefresh.svelte';
	import { refCacheReady, refCacheUpdate, readRefCache } from '$lib/ref-cache';
	import { refCacheUpdateMatches } from '$lib/ref-cache-watch';
	import { reportPageLoadFailure } from '$lib/page-load';
	import { assignIfChanged } from '$lib/state-utils';
	import { featureFlags, isFeatureEnabled } from '$lib/features';
	import { isReceiptScannerAvailable } from '$lib/receipt/receipt-scanner-enabled';

	const receiptScannerActive = $derived(isReceiptScannerAvailable($featureFlags));

	const PAST_TX_PATH = '/api/v2/transactions?kind=manual&limit=10&page=1&sort=date_desc';
	const PLANNED_TX_PATH = '/api/v2/transactions?kind=future&limit=10&page=1&sort=date_desc';
	const BUDGET_PATH = '/api/v2/budgets/summary';
	const TEMPLATES_PATH = '/api/v2/transaction-templates';
	const HOME_TEMPLATE_LIMIT = 12;

	const initialCatalogScope = readStoredCatalogScope();
	let catalogScope = $state<CatalogScope>(initialCatalogScope);
	const DASHBOARD_PATH = $derived(dashboardRefPath(catalogScope));
	let dash = $state<Dashboard | null>(
		readRefCache<Dashboard>(dashboardRefPath(initialCatalogScope))
	);
	let loading = $state(!refCacheReady(dashboardRefPath(initialCatalogScope)));
	let loadError = $state<string | null>(null);
	let catalogLoadGen = 0;
	let txOpen = $state(false);
	let receiptOpen = $state(false);
	let transferOpen = $state(false);
	let editTx = $state<Transaction | null>(null);
	let editTransfer = $state<Transaction | null>(null);
	let repeatTx = $state<Transaction | null>(null);
	let repeatTransfer = $state<Transaction | null>(null);
	let newTxType = $state<'expense' | 'income'>('expense');

	const txLimit = 10;
	const pastCached = readRefCache<{ data: Transaction[]; meta: { total: number } }>(PAST_TX_PATH);
	let pastTx = $state<Transaction[]>(pastCached?.data ?? []);
	let pastTotal = $state(pastCached?.meta.total ?? 0);
	let pastLoading = $state(!refCacheReady(PAST_TX_PATH));
	const plannedCached = readRefCache<{ data: Transaction[]; meta: { total: number } }>(
		PLANNED_TX_PATH
	);
	let plannedTx = $state<Transaction[]>(plannedCached?.data ?? []);
	let plannedTotal = $state(plannedCached?.meta.total ?? 0);
	let plannedLoading = $state(!refCacheReady(PLANNED_TX_PATH));
	const budgetCached = readRefCache<{ items: BudgetSummaryItem[] }>(BUDGET_PATH);
	let budgetItems = $state<BudgetSummaryItem[]>(budgetCached?.items ?? []);
	const templatesCached = readRefCache<TransactionTemplate[]>(TEMPLATES_PATH);
	let templates = $state<TransactionTemplate[]>(templatesCached ?? []);

	const tz = $derived($user?.timezone ?? 'Europe/Moscow');
	const homeTemplates = $derived(templates.slice(0, HOME_TEMPLATE_LIMIT));
	const categoryBudgets = $derived(
		[...budgetItems].filter((b) => b.scope !== 'all_expense').sort((a, b) => b.percent - a.percent)
	);
	const allExpenseBudget = $derived(budgetItems.find((b) => b.scope === 'all_expense'));
	const pastVisible = $derived(dedupeTransferLegs(pastTx));
	const plannedVisible = $derived(dedupeTransferLegs(plannedTx));
	const txSiblings = $derived([...pastTx, ...plannedTx]);
	const hasDebts = $derived(
		dash != null &&
			(dash.debts_summary.i_owe > 0 ||
				dash.debts_summary.owed_to_me > 0 ||
				(dash.debts_summary.by_currency ?? []).some((row) => row.i_owe > 0 || row.owed_to_me > 0))
	);
	const hasCreditCards = $derived(
		dash != null &&
			(dash.credit_cards_summary != null || (dash.credit_cards_by_currency?.length ?? 0) > 0)
	);
	const hasDeposits = $derived(dash != null && dash.deposits_summary != null);
	const depositGoals = $derived(
		(dash?.wallets ?? []).filter((w) => w.type === 'deposit' && w.deposit?.target_amount)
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
	const recentTotal = $derived(pastTotal + plannedTotal);
	const ownForecastFlags = $derived(
		dash ? aggregateForecastLabelFlags(dash.wallets.filter((a) => a.type !== 'credit_card')) : {}
	);
	function budgetProgressClass(status: string) {
		if (status === 'exceeded') return 'bg-red-500';
		if (status === 'warning') return 'bg-amber-500';
		return 'bg-emerald-500';
	}

	onMount(() => {
		void loadAll();
	});

	$effect(() => {
		const update = $refCacheUpdate;
		if (!update || !dash) return;
		if (update.path === DASHBOARD_PATH) {
			void loadDashboard({ silent: true });
		}
		if (refCacheUpdateMatches(update, PAST_TX_PATH)) {
			void loadPastTx({ silent: true });
		}
		if (refCacheUpdateMatches(update, PLANNED_TX_PATH)) {
			void loadPlannedTx({ silent: true });
		}
		if (refCacheUpdateMatches(update, BUDGET_PATH)) {
			void loadBudget({ silent: true });
		}
		if (refCacheUpdateMatches(update, TEMPLATES_PATH)) {
			void loadTemplates({ silent: true });
		}
	});

	async function loadDashboard(opts: { silent?: boolean; gen?: number } = {}) {
		const scope = catalogScope;
		const gen = opts.gen;
		if (!opts.silent && !refCacheReady(dashboardRefPath(scope))) loading = true;
		try {
			const next = await getDashboard(scope);
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			dash = opts.silent ? assignIfChanged(dash, next) : next;
			loadError = null;
		} catch (err) {
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			const msg = reportPageLoadFailure(err, { silent: opts.silent, hasData: !!dash });
			if (msg) loadError = msg;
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

	async function loadPastTx(opts: { silent?: boolean; gen?: number } = {}) {
		const scope = catalogScope;
		const gen = opts.gen;
		if (!opts.silent && !refCacheReady(PAST_TX_PATH)) pastLoading = true;
		try {
			const res = await listTransactions(homeTxParams('manual'));
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			const next = res.data;
			pastTx = opts.silent ? assignIfChanged(pastTx, next) : next;
			pastTotal = opts.silent ? assignIfChanged(pastTotal, res.meta.total) : res.meta.total;
		} catch (err) {
			if (gen !== undefined && gen !== catalogLoadGen) return;
			reportPageLoadFailure(err, { silent: opts.silent, hasData: pastTx.length > 0 });
		} finally {
			if (gen === undefined || gen === catalogLoadGen) pastLoading = false;
		}
	}

	async function loadPlannedTx(opts: { silent?: boolean; gen?: number } = {}) {
		const scope = catalogScope;
		const gen = opts.gen;
		if (!opts.silent && !refCacheReady(PLANNED_TX_PATH)) plannedLoading = true;
		try {
			const res = await listTransactions(homeTxParams('future'));
			if (gen !== undefined && gen !== catalogLoadGen) return;
			if (scope !== catalogScope) return;
			const next = res.data;
			plannedTx = opts.silent ? assignIfChanged(plannedTx, next) : next;
			plannedTotal = opts.silent ? assignIfChanged(plannedTotal, res.meta.total) : res.meta.total;
		} catch (err) {
			if (gen !== undefined && gen !== catalogLoadGen) return;
			reportPageLoadFailure(err, { silent: opts.silent, hasData: plannedTx.length > 0 });
		} finally {
			if (gen === undefined || gen === catalogLoadGen) plannedLoading = false;
		}
	}

	async function loadBudget(opts: { silent?: boolean; gen?: number } = {}) {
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
			budgetItems = opts.silent ? assignIfChanged(budgetItems, next) : next;
		} catch {
			if (!opts.silent && (gen === undefined || gen === catalogLoadGen)) budgetItems = [];
		}
	}

	async function loadTemplates(opts: { silent?: boolean } = {}) {
		if (!isFeatureEnabled('transaction_templates')) {
			templates = [];
			return;
		}
		try {
			const next = await listTransactionTemplates();
			templates = opts.silent ? assignIfChanged(templates, next) : next;
		} catch {
			if (!opts.silent) templates = [];
		}
	}

	async function loadAll(opts: { silent?: boolean } = {}) {
		await loadDashboard(opts);
		await Promise.all([
			loadPastTx(opts),
			loadPlannedTx(opts),
			loadBudget(opts),
			loadTemplates(opts)
		]);
	}

	async function applyTemplate(tpl: TransactionTemplate) {
		try {
			const [wallets, expenseCats, incomeCats, shops, tags] = await Promise.all([
				listWallets('active'),
				listCategories('expense'),
				listCategories('income'),
				listMerchants(),
				listTags()
			]);
			const { tx, warnings } = templateToRepeatFrom(tpl, {
				activeWalletIds: new Set(wallets.map((a) => a.id)),
				categoryIds: new Set([...expenseCats, ...incomeCats].map((c) => c.id)),
				shopIds: new Set(shops.map((m) => m.id)),
				tagIds: new Set(tags.map((t) => t.id))
			});
			if (hasTemplatePrefillWarnings(warnings)) {
				toast($_('templates.prefill.missing'));
			}
			openRepeat(tx);
		} catch (err) {
			toast.fromError(err);
		}
	}

	function openNewTransaction(type: 'expense' | 'income') {
		editTx = null;
		repeatTx = null;
		newTxType = type;
		txOpen = true;
	}

	function openEdit(tx: Transaction) {
		if (tx.credit_payment_linked) return;
		if (tx.type === 'transfer' && tx.transfer_group_id) {
			editTransfer = tx;
			editTx = null;
			repeatTransfer = null;
			repeatTx = null;
			transferOpen = true;
			return;
		}
		editTransfer = null;
		repeatTransfer = null;
		repeatTx = null;
		editTx = tx;
		txOpen = true;
	}

	function openRepeat(tx: Transaction) {
		if (tx.credit_payment_linked) return;
		if (tx.type === 'transfer' && tx.transfer_group_id) {
			editTransfer = null;
			editTx = null;
			repeatTx = null;
			repeatTransfer = tx;
			transferOpen = true;
			return;
		}
		editTransfer = null;
		editTx = null;
		repeatTransfer = null;
		repeatTx = tx;
		newTxType = tx.type === 'income' ? 'income' : 'expense';
		txOpen = true;
	}

	async function saveAsTemplate(tx: Transaction) {
		const ok = await saveTransactionAsTemplate(tx);
		if (ok) await loadTemplates({ silent: true });
	}

	async function removeTx(tx: Transaction) {
		const msg =
			tx.type === 'transfer' && tx.transfer_group_id
				? $_('transactions.confirm.deleteTransfer')
				: $_('transactions.confirm.delete');
		const ok = await confirm({ message: msg, confirmLabel: $_('common.delete'), danger: true });
		if (!ok) return;
		try {
			await deleteTransaction(tx.id);
			toast($_('common.deleted'));
			// Reload dashboard balances + lists (local filter left balances stale).
			await loadAll({ silent: true });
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
		if (cached) dash = cached;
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
			<p class="mt-1 text-3xl font-semibold tabular-nums">
				<MoneyDisplay cents={row.total_balance} currency={row.currency} class="" />
			</p>
			{#if row.total_forecast !== row.total_balance}
				<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
					{$_(forecastWithLabelKey(ownForecastFlags))}:
					<MoneyDisplay cents={row.total_forecast} currency={row.currency} class="" />
				</p>
			{:else}
				<p class="mt-1 text-sm" style:color="var(--text-muted)">
					{$_('dashboard.noUpcomingSubscriptionsOrRecurring')}
				</p>
			{/if}
		</div>
	{:else}
		<div class="card flex h-full flex-col">
			<p class="text-sm" style:color="var(--text-muted)">{$_('dashboard.totalsByCurrency')}</p>
			<p class="mt-1 text-3xl font-semibold tabular-nums">
				<MoneyDisplay cents={0} {currency} class="" />
			</p>
			<p class="mt-1 text-sm" style:color="var(--text-muted)">
				{$_('dashboard.noUpcomingSubscriptionsOrRecurring')}
			</p>
		</div>
	{/each}
{/snippet}

{#snippet depositBlock()}
	<div class="card">
		<p class="text-sm" style:color="var(--text-muted)">{$_('dashboard.deposit')}</p>
		{#if dash?.deposits_summary}
			<p class="mt-1 text-3xl font-semibold tabular-nums">
				<MoneyDisplay value={dash.deposits_summary.total_balance_display} {currency} class="" />
			</p>
		{/if}
	</div>
{/snippet}

{#snippet creditCardsBlock()}
	<div class="card">
		<p class="text-sm" style:color="var(--text-muted)">{$_('dashboard.creditCards')}</p>
		{#if creditCardsByCurrency.length > 0}
			<div class="mt-1 space-y-3">
				{#each creditCardsByCurrency as row (row.currency)}
					<div>
						<p class="text-3xl font-semibold tabular-nums">
							<MoneyDisplay value={row.total_balance_display} currency={row.currency} class="" />
						</p>
						<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
							{$_('wallets.field.creditLimit')}:
							<MoneyDisplay value={row.total_limit_display} currency={row.currency} class="" />
						</p>
					</div>
				{/each}
			</div>
		{:else if dash?.credit_cards_summary}
			<p class="text-3xl font-semibold tabular-nums">
				<MoneyDisplay value={dash.credit_cards_summary.total_balance_display} {currency} class="" />
			</p>
			<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
				{$_('wallets.field.creditLimit')}:
				<MoneyDisplay value={dash.credit_cards_summary.total_limit_display} {currency} class="" />
			</p>
		{/if}
	</div>
{/snippet}

{#snippet debtsBlock(extraClass: string)}
	<a href={resolve('/debts')} class="card {extraClass} transition hover:opacity-90">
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
				{#if dash && dash.debts_summary.i_owe > 0}
					<p class="tabular-nums" style:color="var(--danger)">
						{$_('debts.summary.iOwe')}:
						<MoneyDisplay cents={dash.debts_summary.i_owe} {currency} class="" />
					</p>
				{/if}
				{#if dash && dash.debts_summary.owed_to_me > 0}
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
								<MoneyDisplay
									value={allExpenseBudget.spent_display}
									currency={allExpenseBudget.currency}
									class=""
								/>
								/
								<MoneyDisplay
									value={allExpenseBudget.planned_display}
									currency={allExpenseBudget.currency}
									class=""
								/>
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

<PullToRefresh onRefresh={() => loadAll({ silent: true })}>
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
					<!-- eslint-disable svelte/no-navigation-without-resolve -- query after resolved path -->
					<a
						href={`${resolve('/wallets/new')}?from=${encodeURIComponent('/')}`}
						class="btn-primary hidden sm:inline-flex min-h-11 items-center"
					>
						{$_('wallets.new')}
					</a>
					<!-- eslint-enable svelte/no-navigation-without-resolve -->
				{/if}
				<NewTransactionButtons
					onincome={() => openNewTransaction('income')}
					onexpense={() => openNewTransaction('expense')}
					onreceipt={receiptScannerActive ? () => (receiptOpen = true) : undefined}
					ontransfer={() => {
						editTransfer = null;
						repeatTransfer = null;
						transferOpen = true;
					}}
				/>
			</div>
		</div>

		<PageLoadGate {loading} error={loadError} onretry={() => void loadAll()} inline>
			{#if dash}
				{#if hasCreditCards || hasDeposits}
					<div class="space-y-4">
						<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
							{@render totalsBlock()}
							{#if hasCreditCards}
								{@render creditCardsBlock()}
							{/if}
							{#if hasDeposits}
								{@render depositBlock()}
							{/if}
						</div>
						<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
							{@render debtsBlock('block self-start')}
						</div>
					</div>
				{:else}
					<div class="grid grid-cols-1 gap-4 sm:grid-cols-2 sm:items-stretch">
						{@render totalsBlock()}
						{@render debtsBlock('flex h-full flex-col')}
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
										onclick={() => void applyTemplate(tpl)}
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
															{#if acc.currency}
																<span class="font-normal" style:color="var(--text-muted)"
																	>{acc.currency}</span
																>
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

				<CollapsibleSection
					label={$_('dashboard.recent')}
					count={!pastLoading && !plannedLoading ? recentTotal : null}
				>
					{#if pastLoading && plannedLoading && pastTotal === 0 && plannedTotal === 0}
						<p style:color="var(--text-muted)">{$_('common.loading')}</p>
					{:else}
						<div class="card overflow-hidden">
							{#if !pastLoading && !plannedLoading && pastTotal === 0 && plannedTotal === 0}
								<p
									class="flex min-h-[7rem] items-center justify-center px-4 py-6 text-center text-sm"
									style:color="var(--text-muted)"
								>
									{$_('transactions.empty')}
								</p>
							{:else}
								{#if plannedTotal > 0 || plannedLoading}
									<details
										class:border-b={pastTotal > 0 || pastLoading}
										style:border-color="var(--border)"
									>
										<summary
											class="flex items-center justify-between gap-2 cursor-pointer list-none px-4 py-3 text-sm font-medium select-none [&::-webkit-details-marker]:hidden"
											><span
												>{$_('dashboard.group.planned')}
												<span class="ml-1 font-normal tabular-nums" style:color="var(--text-muted)">
													· {plannedTotal}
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
													onmakeRecurring={(tx) =>
														void goto(
															resolve(`/recurring-operations?from_tx=${encodeURIComponent(tx.id)}`)
														)}
													onmakeSubscription={(tx) =>
														void goto(
															resolve(`/subscriptions?from_tx=${encodeURIComponent(tx.id)}`)
														)}
													onattachSubscription={(tx) =>
														void goto(
															resolve(`/subscriptions?attach_tx=${encodeURIComponent(tx.id)}`)
														)}
													onattachCredit={(tx) =>
														void goto(resolve(`/credits?attach_tx=${encodeURIComponent(tx.id)}`))}
													onreceiptAttached={() => void loadAll({ silent: true })}
													onrepeat={openRepeat}
													onsaveAsTemplate={(tx) => void saveAsTemplate(tx)}
													onedit={openEdit}
													ondelete={(tx) => void removeTx(tx)}
												/>
											</div>
										{/if}
									</details>
								{/if}

								{#if pastTotal > 0 || pastLoading}
									<details open>
										<summary
											class="flex items-center justify-between gap-2 cursor-pointer list-none px-4 py-3 text-sm font-medium select-none [&::-webkit-details-marker]:hidden"
											><span
												>{$_('dashboard.group.past')}
												<span class="ml-1 font-normal tabular-nums" style:color="var(--text-muted)">
													· {pastTotal}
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
													onmakeRecurring={(tx) =>
														void goto(
															resolve(`/recurring-operations?from_tx=${encodeURIComponent(tx.id)}`)
														)}
													onmakeSubscription={(tx) =>
														void goto(
															resolve(`/subscriptions?from_tx=${encodeURIComponent(tx.id)}`)
														)}
													onattachSubscription={(tx) =>
														void goto(
															resolve(`/subscriptions?attach_tx=${encodeURIComponent(tx.id)}`)
														)}
													onattachCredit={(tx) =>
														void goto(resolve(`/credits?attach_tx=${encodeURIComponent(tx.id)}`))}
													onreceiptAttached={() => void loadAll({ silent: true })}
													onrepeat={openRepeat}
													onsaveAsTemplate={(tx) => void saveAsTemplate(tx)}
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

<TransactionForm
	bind:open={txOpen}
	walletId={preferredFamilyWalletId() ?? ''}
	defaultType={newTxType}
	transaction={editTx}
	repeatFrom={repeatTx}
	onclose={() => {
		txOpen = false;
		editTx = null;
		repeatTx = null;
	}}
	onsaved={() => void loadAll({ silent: true })}
/>
<ReceiptImportForm
	bind:open={receiptOpen}
	onclose={() => (receiptOpen = false)}
	onsaved={loadAll}
/>
<TransferForm
	bind:open={transferOpen}
	walletId={preferredFamilyWalletId() ?? ''}
	editTx={editTransfer}
	repeatFrom={repeatTransfer}
	siblings={txSiblings}
	onclose={() => {
		transferOpen = false;
		editTransfer = null;
		repeatTransfer = null;
	}}
	onsaved={() => void loadAll({ silent: true })}
/>
