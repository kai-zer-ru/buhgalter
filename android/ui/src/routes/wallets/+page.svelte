<script lang="ts">
	import IconGlyph from '$lib/components/IconGlyph.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { resolve } from '$app/paths';
	import { _ } from 'svelte-i18n';
	import {
		transferNewPath,
		walletChargeFeePath,
		walletChangeLimitPath,
		walletAutoTopupPath,
		walletNewPath
	} from '$lib/android/form-routes';
	import {
		listWallets,
		listBanks,
		listCurrencies,
		setPrimaryWallet,
		type Wallet,
		type Bank,
		type Currency
	} from '$lib/api/client';
	import { currencySelectOptions } from '$lib/currency';
	import { unarchiveWallet, updateWallet } from '$lib/offline/wallets-api';
	import {
		promptArchiveWallet,
		executeArchiveWallet,
		promptDeleteWallet,
		executeDeleteWallet
	} from '$lib/wallets/wallet-inactive-prompt';
	import { requireOnline } from '$lib/offline/require-online';
	import { isAutoTopupEligible } from '$lib/wallets/auto-topup';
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
	import PageLoadGate from '$lib/components/PageLoadGate.svelte';
	import PullToRefresh from '$lib/components/PullToRefresh.svelte';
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
	import { toast } from '$lib/toast';
	import { user } from '$lib/stores/auth';
	import { applyOutboxToWallets } from '$lib/offline/local-state';
	import { refCacheReady, refCacheReadyAny, refCacheUpdate } from '$lib/offline/ref-cache';
	import { refCachePathMatches } from '$lib/offline/ref-cache-watch';
	import { reportPageLoadFailure } from '$lib/page-load';
	import { outboxTick } from '$lib/offline/store';
	import { dataRefreshTick, localDataTick } from '$lib/offline/sync';
	import { assignIfChanged } from '$lib/state-utils';
	import SectionHeader from '$lib/components/SectionHeader.svelte';

	let walletsBase = $state<Wallet[]>([]);
	let activeWalletsBase = $state<Wallet[]>([]);
	let banks = $state<Bank[]>([]);
	function walletsPath(status: 'active' | 'archived' | 'deleted' | '' = '') {
		return status ? `/api/v2/wallets?status=${status}` : '/api/v2/wallets';
	}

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
	let currencies = $state<Currency[]>([]);
	let savingEditId = $state('');

	const tz = $derived($user?.timezone ?? 'Europe/Moscow');
	const wallets = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		return applyOutboxToWallets(walletsBase, tz);
	});
	const activeWallets = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		return applyOutboxToWallets(activeWalletsBase, tz);
	});
	const bankOptions = $derived(bankSelectOptions(banks));
	const depositBankOptions = $derived(depositBankSelectOptions(banks));
	const currencyOptions = $derived(currencySelectOptions(currencies));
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
		const tick = $dataRefreshTick;
		if (tick === 0 || !ready) return;
		void load({ background: true });
	});

	$effect(() => {
		const update = $refCacheUpdate;
		if (!update || !ready) return;
		const listPath = walletsPath(filter);
		if (refCachePathMatches(update.path, [listPath, walletsPath('active'), '/api/v2/banks'])) {
			void load({ background: true });
		}
	});

	async function load(opts: { filterChange?: boolean; background?: boolean } = {}) {
		const listPath = walletsPath(filter);
		if (opts.filterChange) {
			if (!opts.background && !refCacheReady(listPath)) filterLoading = true;
		} else if (
			!opts?.background &&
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
			walletsBase = opts.background ? assignIfChanged(walletsBase, walletList) : walletList;
			banks = opts.background ? assignIfChanged(banks, bankList) : bankList;
			currencies = opts.background ? assignIfChanged(currencies, currencyList) : currencyList;
			activeWalletsBase = opts.background
				? assignIfChanged(activeWalletsBase, activeList)
				: activeList;
			ready = true;
			loadError = null;
		} catch (err) {
			const msg = reportPageLoadFailure(err, { background: opts.background, hasData: ready });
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

	const paymentOptions = $derived(
		walletSelectOptions(activeWallets.filter((a) => a.type !== 'credit_card'))
	);

	function startEdit(acc: Wallet) {
		editingId = acc.id;
		editName = acc.name;
		editBankId = acc.bank_id ?? '';
		editPaymentWalletId = acc.payment_wallet_id ?? '';
		editInitialBalance = formatWalletInitialBalanceForEdit(acc.initial_balance);
		editCurrency = acc.currency ?? $user?.currency ?? 'RUB';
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
				bank_id:
					acc.type === 'bank' || acc.type === 'credit_card' || acc.type === 'deposit'
						? editBankId
						: undefined,
				initial_balance: toAPIAmount(editInitialBalance),
				credit_limit:
					acc.type === 'credit_card' && acc.credit_limit_display
						? toAPIAmount(acc.credit_limit_display)
						: undefined,
				payment_wallet_id: acc.type === 'credit_card' ? editPaymentWalletId || null : undefined
			});
			walletsBase = walletsBase.map((item) => (item.id === updated.id ? updated : item));
			editingId = null;
			toast($_('common.saved'));
		} catch (err) {
			toast.fromError(err);
		} finally {
			savingEditId = '';
		}
	}

	async function makePrimary(id: string) {
		if (!id || primarySavingId) return;
		if (!requireOnline('offline.onlineOnly.primary')) return;
		primarySavingId = id;
		try {
			const updated = await setPrimaryWallet(id);
			walletsBase = walletsBase.map((acc) => ({
				...acc,
				is_primary: acc.id === updated.id
			}));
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
			walletsBase = walletsBase.filter((acc) => acc.id !== id);
			activeWalletsBase = [...activeWalletsBase, restored];
			if (editingId === id) editingId = null;
			toast($_('common.saved'));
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
						void goto(resolve(transferNewPath({ payCardId: acc.id, from: '/wallets' })));
					}
				},
				{
					icon: 'expense',
					label: $_('wallets.creditCard.chargeFee'),
					disabled: busy || editingId !== null,
					onclick: () => {
						void goto(resolve(walletChargeFeePath(acc.id, '/wallets')));
					}
				},
				{
					icon: 'bank',
					label: $_('wallets.creditCard.changeLimit'),
					disabled: busy || editingId !== null,
					onclick: () => {
						if (!requireOnline('offline.onlineOnly.creditLimit')) return;
						void goto(resolve(walletChangeLimitPath(acc.id, '/wallets')));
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
					void goto(resolve(walletAutoTopupPath(acc.id, '/wallets')));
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

<PullToRefresh onRefresh={() => load({ background: true })}>
	<div class="space-y-6">
		<BackLink
			items={[
				{ href: '/', label: $_('nav.home') },
				{ href: '/wallets', label: $_('wallets.title') }
			]}
		/>

		<SectionHeader title={$_('wallets.title')}>
			{#snippet actions()}
				<a href={resolve(walletNewPath('/wallets'))} class="btn-primary btn-add">
					<IconGlyph icon="add" class="text-xs" />{$_('common.add')}
				</a>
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
							id="edit-currency-{acc.id}"
							label={$_('wallets.field.currency')}
							hint={$_('wallets.currency.locked')}
							bind:value={editCurrency}
							options={currencyOptions}
							disabled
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
									...paymentOptions.filter((o) => o.value !== acc.id)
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
