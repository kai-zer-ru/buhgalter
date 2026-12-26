<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { page } from '$app/stores';
	import { _ } from 'svelte-i18n';
	import {
		listWallets,
		listBanks,
		listCurrencies,
		type Wallet,
		type WalletType,
		type Bank,
		type Currency
	} from '$lib/api/client';
	import { currencySelectOptions } from '$lib/currency';
	import { createWallet } from '$lib/offline/wallets-api';
	import BackLink from '$lib/components/BackLink.svelte';
	import EmptyStateCard from '$lib/components/EmptyStateCard.svelte';
	import MoneyInput from '$lib/components/MoneyInput.svelte';
	import Select from '$lib/components/Select.svelte';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import WalletIcon from '$lib/components/WalletIcon.svelte';
	import { dateOnlyPicker } from '$lib/datetime-picker-standards';
	import { todayDateLocal } from '$lib/dates';
	import { leaveForm } from '$lib/android/form-nav';
	import { parseFormReturnPath } from '$lib/android/form-routes';
	import { debitWallets } from '$lib/credit-card';
	import { walletSelectOptions } from '$lib/select-options';
	import { toast } from '$lib/toast';
	import { user } from '$lib/stores/auth';
	import { reportPageLoadFailure } from '$lib/page-load';
	import { dataRefreshTick } from '$lib/offline/sync';
	import { bankIconUrl } from '$lib/finance';
	import { toAPIAmount } from '$lib/money';
	import ToggleSwitch from '$lib/components/ToggleSwitch.svelte';
	import { familyKindKey, familyMe, inFamily } from '$lib/family/membership';
	import { requireOnline } from '$lib/offline/require-online';
	import { isFeatureEnabled, featureFlags } from '$lib/features';

	const returnTo = $derived(parseFormReturnPath($page.url.searchParams.get('from'), '/wallets'));

	let name = $state('');
	let type = $state<WalletType>('cash');
	let bankId = $state('');
	let bankSearch = $state('');
	let creditLimit = $state('');
	let initialBalance = $state('');
	let paymentWalletId = $state('');
	let shared = $state(false);
	let openedOn = $state('');
	let targetAmount = $state('');
	let targetDate = $state('');
	let interestRate = $state('');
	let interestPeriod = $state('month');
	let interestAnchor = $state('opened_on');
	let interestTime = $state('08:00');
	let alertAt = $state('90');
	const depositOn = $derived(isFeatureEnabled('savings_goals', $featureFlags));
	let currency = $state('RUB');
	let currencies = $state<Currency[]>([]);
	let banks = $state<Bank[]>([]);
	let debitWalletList = $state<Wallet[]>([]);
	let loading = $state(false);
	let loadError = $state<string | null>(null);

	const filteredBanks = $derived(
		banks.filter((b) => b.name.toLowerCase().includes(bankSearch.toLowerCase()))
	);
	const needsBank = $derived(type === 'bank' || type === 'credit_card');
	const showBank = $derived(needsBank || type === 'deposit');
	const paymentOptions = $derived(walletSelectOptions(debitWallets(debitWalletList)));
	const currencyOptions = $derived(currencySelectOptions(currencies));

	onMount(async () => {
		if (!openedOn) openedOn = todayDateLocal($user?.timezone ?? 'Europe/Moscow').slice(0, 10);
		try {
			const [bankList, walletList, currencyList] = await Promise.all([
				listBanks(),
				listWallets(),
				listCurrencies()
			]);
			banks = bankList;
			debitWalletList = walletList;
			currencies = currencyList;
			currency = $user?.currency ?? currencyList[0]?.code ?? 'RUB';
			loadError = null;
		} catch (err) {
			const msg = reportPageLoadFailure(err);
			if (msg) loadError = msg;
		}
	});

	function applyLimitToBalance() {
		if (creditLimit.trim()) initialBalance = creditLimit;
	}

	async function submit(e: Event) {
		e.preventDefault();
		if (shared && !requireOnline()) return;
		loading = true;
		try {
			await createWallet({
				name,
				type,
				bank_id: showBank && bankId ? bankId : undefined,
				initial_balance: toAPIAmount(initialBalance || '0'),
				credit_limit: type === 'credit_card' ? toAPIAmount(creditLimit) : undefined,
				payment_wallet_id: type === 'credit_card' && paymentWalletId ? paymentWalletId : undefined,
				currency,
				shared: inFamily($familyMe) ? shared : undefined,
				...(type === 'deposit'
					? {
							opened_on: openedOn.slice(0, 10),
							target_amount: targetAmount ? toAPIAmount(targetAmount) : undefined,
							target_date: targetDate ? targetDate.slice(0, 10) : undefined,
							interest_rate: interestRate ? Number(interestRate) : undefined,
							interest_period: interestRate ? interestPeriod : undefined,
							interest_anchor:
								interestRate && (interestPeriod === 'month' || interestPeriod === 'year')
									? interestAnchor
									: undefined,
							interest_time_local: interestRate ? interestTime : undefined,
							alert_at_percent: targetAmount ? Number(alertAt) : undefined
						}
					: {})
			});
			dataRefreshTick.update((n) => n + 1);
			await leaveForm(returnTo);
			toast($_('common.saved'));
		} catch (err) {
			toast.fromError(err);
		} finally {
			loading = false;
		}
	}
</script>

<div class="mx-auto max-w-lg space-y-6">
	<BackLink
		items={[
			{ href: '/', label: $_('nav.home') },
			{ href: '/wallets', label: $_('wallets.title') },
			{ href: '/wallets/new', label: $_('wallets.new') }
		]}
	/>
	<h1 class="text-2xl font-semibold tracking-tight">{$_('wallets.new')}</h1>

	{#if loadError}
		<EmptyStateCard message={loadError}>
			<button type="button" class="btn-primary" onclick={() => location.reload()}>
				{$_('common.retry')}
			</button>
		</EmptyStateCard>
	{:else}
		<form class="card space-y-4" onsubmit={submit}>
			<div>
				<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="name">
					{$_('wallets.field.name')}
				</label>
				<input id="name" class="input w-full" bind:value={name} required maxlength="64" />
			</div>

			<div>
				<span class="mb-2 block text-sm" style:color="var(--text-muted)"
					>{$_('wallets.field.type')}</span
				>
				<div class="segmented">
					<button type="button" aria-pressed={type === 'cash'} onclick={() => (type = 'cash')}>
						{$_('wallets.type.cash')}
					</button>
					<button type="button" aria-pressed={type === 'bank'} onclick={() => (type = 'bank')}>
						{$_('wallets.type.bank')}
					</button>
					<button
						type="button"
						aria-pressed={type === 'credit_card'}
						onclick={() => (type = 'credit_card')}
					>
						{$_('wallets.type.credit_card')}
					</button>
					{#if depositOn}
						<button
							type="button"
							aria-pressed={type === 'deposit'}
							onclick={() => (type = 'deposit')}
						>
							{$_('wallets.type.deposit')}
						</button>
					{/if}
				</div>
			</div>

			{#if inFamily($familyMe)}
				<div class="flex items-center gap-2">
					<ToggleSwitch
						checked={shared}
						label={$_(familyKindKey('wallets.shared.toggle', $familyMe.family?.kind))}
						onchange={() => (shared = !shared)}
					/>
					<div>
						<span class="text-sm"
							>{$_(familyKindKey('wallets.shared.toggle', $familyMe.family?.kind))}</span
						>
						<p class="text-xs" style:color="var(--text-muted)">
							{$_(familyKindKey('wallets.shared.toggleHint', $familyMe.family?.kind))}
						</p>
					</div>
				</div>
			{/if}

			<Select
				id="wallet-currency"
				label={$_('wallets.field.currency')}
				hint={$_('wallets.currency.hint')}
				bind:value={currency}
				options={currencyOptions}
				usePortal
			/>

			{#if showBank}
				<div>
					<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="bank-search">
						{$_('wallets.field.bank')}
					</label>
					<input
						id="bank-search"
						class="input mb-2 w-full"
						placeholder={$_('wallets.bank.search')}
						bind:value={bankSearch}
					/>
					<div
						class="max-h-48 space-y-1 overflow-y-auto rounded-lg border p-2"
						style:border-color="var(--border)"
					>
						{#if type === 'deposit' && $_('wallets.type.cash')
								.toLowerCase()
								.includes(bankSearch.toLowerCase())}
							<button
								type="button"
								class="flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left transition hover:opacity-80"
								style:background-color={!bankId
									? 'color-mix(in srgb, var(--primary) 12%, transparent)'
									: 'transparent'}
								onclick={() => (bankId = '')}
							>
								<WalletIcon type="cash" size={32} />
								<span>{$_('wallets.type.cash')}</span>
							</button>
						{/if}
						{#each filteredBanks as bank (bank.id)}
							<button
								type="button"
								class="flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left transition hover:opacity-80"
								style:background-color={bankId === bank.id
									? 'color-mix(in srgb, var(--primary) 12%, transparent)'
									: 'transparent'}
								onclick={() => (bankId = bank.id)}
							>
								<img
									src={bankIconUrl(bank.icon_path)}
									alt=""
									class="h-8 w-8 rounded-lg"
									width="32"
									height="32"
								/>
								<span>{bank.name}</span>
							</button>
						{/each}
					</div>
				</div>
			{/if}

			{#if type === 'deposit'}
				<DateTimePicker
					id="opened-on"
					label={$_('wallets.deposit.openedOn')}
					bind:value={openedOn}
					{...dateOnlyPicker}
					usePortal
					required
				/>
				<div>
					<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="target-amount">
						{$_('wallets.deposit.target')}
					</label>
					<MoneyInput id="target-amount" bind:value={targetAmount} />
				</div>
				{#if targetAmount}
					<DateTimePicker
						id="target-date"
						label={$_('wallets.deposit.targetDate')}
						bind:value={targetDate}
						{...dateOnlyPicker}
						usePortal
					/>
					<div>
						<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="alert-at">
							{$_('wallets.deposit.alert')}
						</label>
						<input
							id="alert-at"
							class="input w-full"
							type="number"
							min="0"
							max="100"
							bind:value={alertAt}
						/>
					</div>
				{/if}
				<div>
					<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="interest-rate">
						{$_('wallets.deposit.rate')}
					</label>
					<input id="interest-rate" class="input w-full" bind:value={interestRate} />
				</div>
				{#if interestRate}
					<Select
						label={$_('wallets.deposit.period')}
						bind:value={interestPeriod}
						options={[
							{ value: 'day', label: $_('wallets.deposit.period.day') },
							{ value: 'work_day', label: $_('wallets.deposit.period.work_day') },
							{ value: 'week', label: $_('wallets.deposit.period.week') },
							{ value: 'month', label: $_('wallets.deposit.period.month') },
							{ value: 'year', label: $_('wallets.deposit.period.year') }
						]}
						usePortal
					/>
					{#if interestPeriod === 'month' || interestPeriod === 'year'}
						<Select
							label={$_('wallets.deposit.anchor')}
							bind:value={interestAnchor}
							options={[
								{ value: 'opened_on', label: $_('wallets.deposit.anchor.opened_on') },
								{ value: 'calendar', label: $_('wallets.deposit.anchor.calendar') }
							]}
							usePortal
						/>
					{/if}
					<div>
						<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="interest-time">
							{$_('wallets.deposit.time')}
						</label>
						<input id="interest-time" class="input w-full" type="time" bind:value={interestTime} use:nativeTimePicker />
					</div>
				{/if}
			{/if}

			{#if type === 'credit_card'}
				<div>
					<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="credit-limit">
						{$_('wallets.field.creditLimit')}
					</label>
					<MoneyInput id="credit-limit" bind:value={creditLimit} required />
				</div>
				<Select
					label={$_('wallets.field.paymentWallet')}
					bind:value={paymentWalletId}
					options={[
						{ value: '', label: $_('wallets.creditCard.paymentWalletDefault') },
						...paymentOptions
					]}
					usePortal
				/>
			{/if}

			<div>
				<label class="mb-1 block text-sm" style:color="var(--text-muted)" for="balance">
					{$_('wallets.field.balance')}
				</label>
				<MoneyInput id="balance" bind:value={initialBalance} />
				{#if type === 'credit_card'}
					<button type="button" class="btn-ghost mt-1 text-sm" onclick={applyLimitToBalance}>
						{$_('wallets.creditCard.limitButton')}
					</button>
				{/if}
			</div>

			<div
				class="flex flex-row-reverse justify-start gap-2 border-t pt-4"
				style:border-color="var(--border)"
			>
				<button
					type="submit"
					class="btn-primary"
					disabled={loading ||
						(needsBank && !bankId) ||
						(type === 'credit_card' && !creditLimit.trim())}
				>
					{loading ? $_('common.loading') : $_('common.create')}
				</button>
				<a href={resolve('/wallets')} class="btn-ghost">{$_('common.cancel')}</a>
			</div>
		</form>
	{/if}
</div>
