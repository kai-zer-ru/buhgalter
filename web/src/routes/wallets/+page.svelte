<script lang="ts">
	import IconGlyph from '$lib/components/IconGlyph.svelte';
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import { resolve } from '$app/paths';
	import { _ } from 'svelte-i18n';
	import {
		ApiError,
		listWallets,
		listBanks,
		listCurrencies,
		setPrimaryWallet,
		unarchiveWallet,
		updateWallet,
		type Wallet,
		type Bank,
		type Currency
	} from '$lib/api/client';
	import {
		promptArchiveWallet,
		executeArchiveWallet,
		promptDeleteWallet,
		executeDeleteWallet
	} from '$lib/wallets/wallet-inactive-prompt';
	import CreditCardChangeLimitForm from '$lib/components/CreditCardChangeLimitForm.svelte';
	import CreditCardFeeForm from '$lib/components/CreditCardFeeForm.svelte';
	import TransferForm from '$lib/components/TransferForm.svelte';
	import { isAutoTopupEligible } from '$lib/wallets/auto-topup';
	import WalletAutoTopupDialog from '$lib/components/WalletAutoTopupDialog.svelte';
	import { featureFlags, isFeatureEnabled } from '$lib/features';
	import {
		groupWalletsForDisplay,
		groupWalletsByOwnership,
		walletGroupLabelKey,
		walletOwnershipLabelKey
	} from '$lib/wallets/group-by-type';
	import FamilyBadge from '$lib/components/FamilyBadge.svelte';
	import { familyMe } from '$lib/family/membership';
	import {
		canShareWallet,
		canUnshareWallet,
		promptShareWallet,
		promptUnshareWallet
	} from '$lib/family/share-wallet';
	import { isCreditCard } from '$lib/credit-card';
	import BackLink from '$lib/components/BackLink.svelte';
	import WalletIcon from '$lib/components/WalletIcon.svelte';
	import EmptyStateCard from '$lib/components/EmptyStateCard.svelte';
	import PageTabs from '$lib/components/PageTabs.svelte';
	import MoneyInput from '$lib/components/MoneyInput.svelte';
	import RowActionsMenu, { type RowAction } from '$lib/components/RowActionsMenu.svelte';
	import Select from '$lib/components/Select.svelte';
	import {
		walletSelectOptions,
		bankSelectOptions,
		depositBankSelectOptions
	} from '$lib/select-options';
	import MoneyDisplay from '$lib/components/MoneyDisplay.svelte';
	import { canSetAsPrimary, formatWalletInitialBalanceForEdit } from '$lib/wallets';
	import { formatMoneyForInput, toAPIAmount } from '$lib/money';
	import { currencySelectOptions } from '$lib/currency';
	import { currencySymbol } from '$lib/finance';
	import { toast } from '$lib/toast';
	import { user } from '$lib/stores/auth';
	import { refCacheReady, refCacheReadyAny, refCacheUpdate } from '$lib/ref-cache';
	import { refCacheUpdateMatches } from '$lib/ref-cache-watch';
	import { reportPageLoadFailure } from '$lib/page-load';
	import { assignIfChanged } from '$lib/state-utils';
	import SectionHeader from '$lib/components/SectionHeader.svelte';
	import PageLoadGate from '$lib/components/PageLoadGate.svelte';
	import PullToRefresh from '$lib/components/PullToRefresh.svelte';

	function walletsPath(status: 'active' | 'archived' | 'deleted' | '' = '') {
		return status ? `/api/v2/wallets?status=${status}` : '/api/v2/wallets';
	}

	let wallets = $state<Wallet[]>([]);
	let activeWallets = $state<Wallet[]>([]);
	let banks = $state<Bank[]>([]);
	let filter = $state<'active' | 'archived' | 'deleted'>('active');
	let loading = $state(
		!refCacheReady(walletsPath('active')) &&
			!refCacheReady(walletsPath()) &&
			!refCacheReady('/api/v2/banks')
	);
	let filterLoading = $state(false);
	let ready = $state(false);
	let loadError = $state<string | null>(null);
	let primarySavingId = $state('');
	let actionSavingId = $state('');
	let editingId = $state<string | null>(null);
	let editName = $state('');
	let editBankId = $state('');
	let editPaymentWalletId = $state('');
	let editInitialBalance = $state('');
	let editCurrency = $state('');
	let currencyLocked = $state(false);
	let currencies = $state<Currency[]>([]);
	let payOpen = $state(false);
	let feeOpen = $state(false);
	let changeLimitOpen = $state(false);
	let autoTopupOpen = $state(false);
	let actionCard = $state<Wallet | null>(null);
	let savingEditId = $state('');

	const bankOptions = $derived(bankSelectOptions(banks));
	const depositBankOptions = $derived(depositBankSelectOptions(banks));
	const walletGroups = $derived(groupWalletsForDisplay(wallets));
	const walletSections = $derived(groupWalletsByOwnership(walletGroups));
	const showOwnershipHeadings = $derived(
		walletGroups.some((group) => group.ownership === 'family')
	);

	onMount(() => {
		const status = $page.url.searchParams.get('status');
		if (status === 'archived' || status === 'deleted') {
			filter = status;
		}
		void load();
	});

	$effect(() => {
		const update = $refCacheUpdate;
		if (!update || !ready) return;
		const listPath = walletsPath(filter);
		if (refCacheUpdateMatches(update, [listPath, walletsPath('active'), '/api/v2/banks'])) {
			void load({ silent: true });
		}
	});

	async function load(opts: { filterChange?: boolean; silent?: boolean } = {}) {
		const listPath = walletsPath(filter);
		if (opts.filterChange) {
			if (!opts.silent && !refCacheReady(listPath)) filterLoading = true;
		} else if (
			!opts.silent &&
			!refCacheReadyAny([listPath, walletsPath('active'), '/api/v2/banks'])
		) {
			loading = true;
		}
		try {
			const [walletList, bankList, activeList, currencyList] = await Promise.all([
				listWallets(filter),
				listBanks(),
				listWallets('active'),
				listCurrencies()
			]);
			wallets = opts.silent ? assignIfChanged(wallets, walletList) : walletList;
			banks = opts.silent ? assignIfChanged(banks, bankList) : bankList;
			activeWallets = opts.silent ? assignIfChanged(activeWallets, activeList) : activeList;
			currencies = opts.silent ? assignIfChanged(currencies, currencyList) : currencyList;
			ready = true;
			loadError = null;
		} catch (err) {
			const msg = reportPageLoadFailure(err, { silent: opts.silent, hasData: ready });
			if (msg) loadError = msg;
		} finally {
			loading = false;
			filterLoading = false;
		}
	}

	function setFilter(next: 'active' | 'archived' | 'deleted') {
		if (next === filter) return;
		filter = next;
		void load({ filterChange: true });
	}

	const currencyOptions = $derived(currencySelectOptions(currencies));

	function startEdit(acc: Wallet) {
		editingId = acc.id;
		editName = acc.name;
		editBankId = acc.bank_id ?? '';
		editPaymentWalletId = acc.payment_wallet_id ?? '';
		editInitialBalance = formatWalletInitialBalanceForEdit(acc.initial_balance);
		editCurrency = acc.currency ?? $user?.currency ?? '';
		currencyLocked = false;
	}

	function cancelEdit() {
		editingId = null;
	}

	function applyLimitToBalance(acc: Wallet) {
		if (acc.credit_limit_display) editInitialBalance = acc.credit_limit_display;
	}

	async function saveEdit(e: Event, acc: Wallet) {
		e.preventDefault();
		if (savingEditId) return;
		savingEditId = acc.id;
		try {
			const updated = await updateWallet(acc.id, {
				name: editName,
				currency: editCurrency || undefined,
				bank_id:
					acc.type === 'bank' || acc.type === 'credit_card' || acc.type === 'deposit'
						? editBankId
						: undefined,
				initial_balance: toAPIAmount(editInitialBalance),
				payment_wallet_id: acc.type === 'credit_card' ? editPaymentWalletId || null : undefined
			});
			wallets = wallets.map((item) => (item.id === updated.id ? updated : item));
			editingId = null;
			toast($_('common.saved'));
		} catch (err) {
			if (err instanceof ApiError && err.code === 'ERR_WALLET_CURRENCY_LOCKED') {
				currencyLocked = true;
			}
			toast.fromError(err);
		} finally {
			savingEditId = '';
		}
	}

	async function makePrimary(id: string) {
		if (!id || primarySavingId) return;
		primarySavingId = id;
		try {
			const updated = await setPrimaryWallet(id);
			wallets = wallets.map((acc) => ({
				...acc,
				is_primary: acc.id === updated.id
			}));
			void load({ silent: true });
		} catch (err) {
			toast.fromError(err);
		} finally {
			primarySavingId = '';
		}
	}

	async function archive(id: string) {
		if (!id || actionSavingId) return;
		const acc = wallets.find((a) => a.id === id);
		if (!acc) return;
		const confirmed = await promptArchiveWallet({ acc, activeWallets });
		if (!confirmed.ok) return;
		actionSavingId = id;
		try {
			await executeArchiveWallet(acc, confirmed.transferToWalletId);
			if (editingId === id) editingId = null;
			await load({ filterChange: true });
			toast($_('common.saved'));
		} catch (err) {
			toast.fromError(err);
		} finally {
			actionSavingId = '';
		}
	}

	async function unarchive(id: string) {
		if (!id || actionSavingId) return;
		actionSavingId = id;
		try {
			const restored = await unarchiveWallet(id);
			wallets = wallets.filter((acc) => acc.id !== id);
			activeWallets = [...activeWallets, restored];
			if (editingId === id) editingId = null;
			toast($_('common.saved'));
		} catch (err) {
			toast.fromError(err);
		} finally {
			actionSavingId = '';
		}
	}

	async function remove(acc: Wallet) {
		if (!acc.id || actionSavingId) return;
		const confirmed = await promptDeleteWallet({ acc, activeWallets });
		if (!confirmed.ok) return;
		actionSavingId = acc.id;
		try {
			await executeDeleteWallet(acc, confirmed.transferToWalletId);
			filter = 'deleted';
			await load({ filterChange: true });
			if (editingId === acc.id) editingId = null;
			toast($_('common.deleted'));
		} catch (err) {
			toast.fromError(err);
		} finally {
			actionSavingId = '';
		}
	}

	async function onShare(acc: Wallet) {
		const result = await promptShareWallet(acc, wallets);
		if (result) await load();
	}

	async function onUnshare(acc: Wallet) {
		const result = await promptUnshareWallet(acc);
		if (result) await load();
	}

	function walletActions(acc: Wallet): RowAction[] {
		if (filter === 'deleted') return [];
		const busy = actionSavingId === acc.id || primarySavingId === acc.id || savingEditId === acc.id;
		const actions: RowAction[] = [];
		if (filter === 'active' && isCreditCard(acc)) {
			actions.push(
				{
					icon: 'transfer',
					label: $_('wallets.creditCard.pay'),
					disabled: busy || editingId !== null,
					onclick: () => {
						actionCard = acc;
						payOpen = true;
					}
				},
				{
					icon: 'expense',
					label: $_('wallets.creditCard.chargeFee'),
					disabled: busy || editingId !== null,
					onclick: () => {
						actionCard = acc;
						feeOpen = true;
					}
				},
				{
					icon: 'bank',
					label: $_('wallets.creditCard.changeLimit'),
					disabled: busy || editingId !== null,
					onclick: () => {
						actionCard = acc;
						changeLimitOpen = true;
					}
				}
			);
		}
		if (filter === 'active' && canShareWallet(acc, $familyMe)) {
			actions.push({
				icon: 'share',
				label: $_('wallets.share'),
				disabled: busy || editingId !== null,
				onclick: () => void onShare(acc)
			});
		}
		if (filter === 'active' && canUnshareWallet(acc, $familyMe)) {
			actions.push({
				icon: 'transfer',
				label: $_('wallets.unshare'),
				disabled: busy || editingId !== null,
				onclick: () => void onUnshare(acc)
			});
		}
		actions.push({
			icon: 'edit',
			label: $_('wallets.action.edit'),
			disabled: busy || (editingId !== null && editingId !== acc.id),
			onclick: () => startEdit(acc)
		});
		if (
			filter === 'active' &&
			isFeatureEnabled('balance_maintenance', $featureFlags) &&
			isAutoTopupEligible(acc)
		) {
			actions.push({
				icon: 'transfer',
				label: $_('wallets.action.autoTopup'),
				disabled: busy || editingId !== null,
				onclick: () => {
					actionCard = acc;
					autoTopupOpen = true;
				}
			});
		}
		if (filter === 'active' && canSetAsPrimary(acc)) {
			actions.push({
				icon: 'save',
				label: $_('wallets.primary.set'),
				disabled: busy || editingId !== null,
				onclick: () => void makePrimary(acc.id)
			});
		}
		if (filter === 'active') {
			actions.push({
				icon: 'archive',
				label: $_('wallets.action.archive'),
				disabled: busy || editingId !== null,
				onclick: () => void archive(acc.id)
			});
		} else if (filter === 'archived') {
			actions.push({
				icon: 'archive',
				label: $_('wallets.action.unarchive'),
				disabled: busy || editingId !== null,
				onclick: () => void unarchive(acc.id)
			});
		}
		actions.push({
			icon: 'delete',
			label: $_('common.delete'),
			variant: 'danger',
			disabled: busy || editingId !== null,
			onclick: () => void remove(acc)
		});
		return actions;
	}
</script>

<svelte:head>
	<title>{$_('wallets.title')} — {$_('app.title')}</title>
</svelte:head>

<PullToRefresh onRefresh={() => load({ silent: true })}>
	<div class="space-y-6">
		<BackLink
			items={[
				{ href: '/', label: $_('nav.home') },
				{ href: '/wallets', label: $_('wallets.title') }
			]}
		/>

		<SectionHeader title={$_('wallets.title')}>
			{#snippet actions()}
				<!-- eslint-disable svelte/no-navigation-without-resolve -- query after resolved path -->
				<a
					href={`${resolve('/wallets/new')}?from=${encodeURIComponent('/wallets')}`}
					class="btn-primary btn-add"
				>
					<IconGlyph icon="add" class="text-xs" />{$_('common.add')}
				</a>
				<!-- eslint-enable svelte/no-navigation-without-resolve -->
			{/snippet}
		</SectionHeader>

		<PageTabs
			active={filter}
			tabs={[
				{ id: 'active', label: $_('wallets.filter.active') },
				{ id: 'archived', label: $_('wallets.filter.archived') },
				{ id: 'deleted', label: $_('wallets.filter.deleted') }
			]}
			onchange={(next) => setFilter(next as 'active' | 'archived' | 'deleted')}
		/>

		<PageLoadGate {loading} error={loadError} onretry={() => void load()} inline>
			{#if wallets.length === 0 && filterLoading}
				<EmptyStateCard message={$_('common.loading')} ariaBusy />
			{:else if wallets.length === 0}
				<EmptyStateCard message={$_('wallets.empty')} />
			{:else}
				<div class="relative space-y-6" class:opacity-60={filterLoading}>
					{#if filterLoading}
						<p
							class="pointer-events-none absolute inset-x-0 top-0 py-2 text-center text-sm"
							style:color="var(--text-muted)"
						>
							{$_('common.loading')}
						</p>
					{/if}
					{#each walletSections as section (section.ownership)}
						<section class="space-y-6">
							{#if showOwnershipHeadings}
								<h2 class="text-lg font-semibold">
									{$_(walletOwnershipLabelKey(section.ownership, $familyMe.family?.kind))}
								</h2>
							{/if}
							{#each section.groups as group (`${group.kind}`)}
								<div>
									<h3 class="mb-3 px-1 text-base font-semibold">
										{$_(walletGroupLabelKey(group.kind))}
										<span class="font-normal tabular-nums" style:color="var(--text-muted)">
											· {group.wallets.length}
										</span>
									</h3>
									<div class="grid gap-4 sm:grid-cols-2">
										{#each group.wallets as acc (acc.id)}
											{@render walletCard(acc)}
										{/each}
									</div>
								</div>
							{/each}
						</section>
					{/each}
				</div>
			{/if}
		</PageLoadGate>
	</div>
</PullToRefresh>

{#snippet walletCard(acc: Wallet)}
	<div class="card">
		{#if editingId === acc.id}
			<form class="space-y-3" onsubmit={(e) => saveEdit(e, acc)}>
				<div class="flex items-start gap-3">
					<WalletIcon type={acc.type} bankIcon={acc.bank_icon} size={48} />
					<div class="min-w-0 flex-1 space-y-3">
						<div>
							<label
								class="mb-1 block text-sm"
								style:color="var(--text-muted)"
								for="edit-name-{acc.id}"
							>
								{$_('wallets.field.name')}
							</label>
							<!-- svelte-ignore a11y_autofocus -->
							<input
								id="edit-name-{acc.id}"
								class="input w-full"
								bind:value={editName}
								required
								maxlength="64"
								autofocus
							/>
						</div>
						<Select
							id="wallet-currency"
							label={$_('wallets.field.currency')}
							hint={currencyLocked ? $_('wallets.currency.locked') : $_('wallets.currency.hint')}
							bind:value={editCurrency}
							options={currencyOptions}
							disabled={currencyLocked}
							usePortal
						/>
						{#if acc.type === 'bank' || acc.type === 'credit_card' || acc.type === 'deposit'}
							<Select
								label={$_('wallets.field.bank')}
								bind:value={editBankId}
								options={acc.type === 'deposit' ? depositBankOptions : bankOptions}
								usePortal
							/>
						{/if}
						{#if acc.type === 'credit_card'}
							{#if acc.credit_limit_display}
								<div>
									<label class="field-label" for="edit-credit-limit-{acc.id}">
										{$_('wallets.field.creditLimit')}
									</label>
									<MoneyInput
										id="edit-credit-limit-{acc.id}"
										value={formatMoneyForInput(acc.credit_limit_display)}
										readonly
									/>
								</div>
							{/if}
							<Select
								label={$_('wallets.field.paymentWallet')}
								bind:value={editPaymentWalletId}
								options={[
									{ value: '', label: $_('wallets.creditCard.paymentWalletDefault') },
									...walletSelectOptions(
										activeWallets.filter(
											(a) =>
												a.type !== 'credit_card' &&
												a.id !== acc.id &&
												a.currency === (editCurrency || acc.currency)
										)
									)
								]}
								usePortal
							/>
						{/if}
						<div>
							<label
								class="mb-1 block text-sm"
								style:color="var(--text-muted)"
								for="edit-balance-{acc.id}"
							>
								{$_('wallets.field.balance')}
							</label>
							<MoneyInput id="edit-balance-{acc.id}" bind:value={editInitialBalance} />
							{#if acc.type === 'credit_card'}
								<button
									type="button"
									class="btn-ghost mt-1 text-sm"
									onclick={() => applyLimitToBalance(acc)}
								>
									{$_('wallets.creditCard.limitButton')}
								</button>
							{/if}
						</div>
						<div class="flex flex-wrap gap-2">
							<button
								type="submit"
								class="btn-primary"
								disabled={savingEditId === acc.id ||
									((acc.type === 'bank' || acc.type === 'credit_card') && !editBankId)}
							>
								{savingEditId === acc.id ? $_('common.loading') : $_('common.save')}
							</button>
							<button type="button" class="btn-ghost" onclick={cancelEdit}>
								{$_('common.cancel')}
							</button>
						</div>
					</div>
				</div>
			</form>
		{:else}
			<div class="flex items-center gap-3">
				<a
					href={resolve(`/wallets/${acc.id}`)}
					class="flex min-w-0 flex-1 items-center gap-4 transition hover:opacity-90"
				>
					<WalletIcon type={acc.type} bankIcon={acc.bank_icon} size={48} />
					<div class="min-w-0 flex-1">
						<div class="flex items-center gap-1.5">
							<p class="truncate font-medium">{acc.name}</p>
							{#if acc.scope === 'family'}
								<FamilyBadge compact />
							{/if}
							{#if acc.currency}
								<span class="shrink-0 text-sm font-normal" style:color="var(--text-muted)">
									{currencySymbol(acc.currency)}
								</span>
							{/if}
							{#if acc.is_primary}
								<span
									class="badge badge-success shrink-0"
									title={$_('wallets.primary.badge')}
									aria-label={$_('wallets.primary.badge')}>{$_('wallets.primary.short')}</span
								>
							{/if}
						</div>
						<p class="mt-1 text-xl font-semibold tabular-nums">
							<MoneyDisplay value={acc.balance_display} currency={acc.currency} class="" />
						</p>
						{#if acc.credit_limit_display}
							<p class="mt-0.5 text-sm tabular-nums" style:color="var(--text-muted)">
								{$_('wallets.field.creditLimit')}:
								<MoneyDisplay value={acc.credit_limit_display} currency={acc.currency} class="" />
							</p>
						{/if}
					</div>
				</a>
				{#if filter !== 'deleted'}
					<RowActionsMenu actions={walletActions(acc)} />
				{/if}
			</div>
		{/if}
	</div>
{/snippet}

{#if actionCard}
	<TransferForm
		bind:open={payOpen}
		walletId={actionCard.id}
		creditCardPay={actionCard}
		onclose={() => {
			payOpen = false;
			actionCard = null;
		}}
		onsaved={load}
	/>
	<CreditCardFeeForm
		bind:open={feeOpen}
		wallet={actionCard}
		onclose={() => {
			feeOpen = false;
			actionCard = null;
		}}
		onsaved={load}
	/>
	<CreditCardChangeLimitForm
		bind:open={changeLimitOpen}
		wallet={actionCard}
		onclose={() => {
			changeLimitOpen = false;
			actionCard = null;
		}}
		onsaved={load}
	/>
	<WalletAutoTopupDialog
		bind:open={autoTopupOpen}
		wallet={actionCard}
		onclose={() => {
			autoTopupOpen = false;
			actionCard = null;
		}}
		onsaved={load}
	/>
{/if}
