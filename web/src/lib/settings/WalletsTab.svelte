<script lang="ts">
	import IconGlyph from '$lib/components/IconGlyph.svelte';
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { _ } from 'svelte-i18n';
	import { listWallets, setPrimaryWallet, type Wallet } from '$lib/api/client';
	import { canSetAsPrimary } from '$lib/wallets';
	import WalletIcon from '$lib/components/WalletIcon.svelte';
	import EmptyStateCard from '$lib/components/EmptyStateCard.svelte';
	import PageTabs from '$lib/components/PageTabs.svelte';
	import SectionHeader from '$lib/components/SectionHeader.svelte';
	import MoneyDisplay from '$lib/components/MoneyDisplay.svelte';
	import { toast } from '$lib/toast';
	import { currencySymbol } from '$lib/finance';

	let wallets = $state<Wallet[]>([]);
	let filter = $state<'active' | 'archived' | 'deleted'>('active');
	let loading = $state(true);
	let filterLoading = $state(false);

	async function load(opts: { filterChange?: boolean } = {}) {
		if (opts?.filterChange) {
			filterLoading = true;
		} else {
			loading = true;
		}
		try {
			wallets = await listWallets(filter);
		} catch (err) {
			toast.fromError(err);
		} finally {
			loading = false;
			filterLoading = false;
		}
	}

	onMount(() => {
		void load();
	});

	function setFilter(next: 'active' | 'archived' | 'deleted') {
		if (next === filter) return;
		filter = next;
		void load({ filterChange: true });
	}

	async function makePrimary(id: string) {
		if (wallets.find((a) => a.id === id)?.is_primary) return;
		try {
			await setPrimaryWallet(id);
			wallets = wallets.map((a) => ({ ...a, is_primary: a.id === id }));
		} catch (err) {
			toast.fromError(err);
		}
	}
</script>

<div class="space-y-6">
	<SectionHeader title={$_('wallets.title')}>
		{#snippet actions()}
			<a href={resolve('/wallets/new')} class="btn-primary btn-add">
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

	{#if loading}
		<p style:color="var(--text-muted)">{$_('common.loading')}</p>
	{:else if wallets.length === 0 && filterLoading}
		<EmptyStateCard message={$_('common.loading')} ariaBusy />
	{:else if wallets.length === 0}
		<EmptyStateCard message={$_('wallets.empty')} />
	{:else}
		<div class="relative grid gap-4 sm:grid-cols-2" class:opacity-60={filterLoading}>
			{#if filterLoading}
				<p
					class="pointer-events-none absolute inset-x-0 top-0 py-2 text-center text-sm"
					style:color="var(--text-muted)"
				>
					{$_('common.loading')}
				</p>
			{/if}
			{#each wallets as acc (acc.id)}
				<div class="card flex items-center gap-3 transition hover:opacity-90 sm:gap-4">
					<a href={resolve(`/wallets/${acc.id}`)} class="flex min-w-0 flex-1 items-center gap-4">
						<WalletIcon type={acc.type} bankIcon={acc.bank_icon} size={48} />
						<div class="min-w-0 flex-1">
							<div class="truncate font-medium">
								{acc.name}
								{#if acc.currency}
									<span class="font-normal"> {currencySymbol(acc.currency)}</span>
								{/if}
							</div>
							<div class="text-sm" style:color="var(--text-muted)">
								{#if acc.type === 'bank' && acc.bank_name}
									{acc.bank_name}
								{:else}
									{$_('wallets.type.cash')}
								{/if}
							</div>
						</div>
					</a>
					{#if filter === 'active' && (acc.is_primary || canSetAsPrimary(acc))}
						<button
							type="button"
							class="btn-icon btn-ghost shrink-0"
							title={acc.is_primary ? $_('wallets.primary.badge') : $_('wallets.primary.set')}
							aria-pressed={acc.is_primary}
							aria-label={acc.is_primary
								? $_('wallets.primary.badge')
								: $_('wallets.primary.set')}
							style:color={acc.is_primary ? 'var(--primary)' : 'var(--text-muted)'}
							disabled={acc.is_primary}
							onclick={() => void makePrimary(acc.id)}
						>
							{acc.is_primary ? '★' : '☆'}
						</button>
					{/if}
					<div class="shrink-0 text-right font-semibold tabular-nums">
						<MoneyDisplay value={acc.balance_display} currency={acc.currency} class="" />
					</div>
				</div>
			{/each}
		</div>
	{/if}
</div>
