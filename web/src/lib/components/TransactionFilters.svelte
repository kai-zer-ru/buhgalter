<script lang="ts">
	import { _ } from 'svelte-i18n';
	import type { Wallet, Category, Shop, Tag } from '$lib/api/client';
	import { categorySelectLabel } from '$lib/category-label';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import { dateOnlyPicker } from '$lib/datetime-picker-standards';
	import FilterPanel from '$lib/components/FilterPanel.svelte';
	import Select from '$lib/components/Select.svelte';
	import { walletSelectOptions, categorySelectOptions } from '$lib/select-options';
	import { refsForWallet } from '$lib/family/refs-for-wallet';

	type Props = {
		fromLocal: string;
		toLocal: string;
		type: string;
		categoryId: string;
		walletId: string;
		kind: string;
		search: string;
		shopId: string;
		tagId: string;
		wallets?: Wallet[];
		categories?: Category[];
		shops?: Shop[];
		tags?: Tag[];
		showWallet?: boolean;
		showCategory?: boolean;
		showType?: boolean;
		showKind?: boolean;
		expandSearchToEnd?: boolean;
		onreset: () => void;
	};

	let {
		fromLocal = $bindable(),
		toLocal = $bindable(),
		type = $bindable(),
		categoryId = $bindable(),
		walletId = $bindable(),
		kind = $bindable(),
		search = $bindable(),
		shopId = $bindable(''),
		tagId = $bindable(''),
		wallets = [],
		categories = [],
		shops = [],
		tags = [],
		showWallet = true,
		showCategory = true,
		showType = true,
		showKind = true,
		expandSearchToEnd = false,
		onreset
	}: Props = $props();

	const typeOptions = $derived([
		{ value: '', label: $_('transactions.filter.all') },
		{ value: 'expense', label: $_('transactions.type.expense') },
		{ value: 'income', label: $_('transactions.type.income') }
	]);

	const walletOptions = $derived([
		{ value: '', label: $_('import.export.all_wallets') },
		...walletSelectOptions(wallets)
	]);

	const selectedAcc = $derived(wallets.find((acc) => acc.id === walletId));
	const scopedCategories = $derived(
		walletId ? refsForWallet(selectedAcc, categories) : categories
	);
	const scopedMerchants = $derived(walletId ? refsForWallet(selectedAcc, shops) : shops);
	const scopedTags = $derived(walletId ? refsForWallet(selectedAcc, tags) : tags);
	const filteredCategories = $derived(
		type === 'income' || type === 'expense'
			? scopedCategories.filter((cat) => cat.type === type)
			: scopedCategories
	);

	const categoryOptions = $derived([
		{ value: '', label: $_('import.export.all_categories') },
		...categorySelectOptions(filteredCategories, (cat) => categorySelectLabel(cat, categories))
	]);

	$effect(() => {
		if (type !== 'income' && type !== 'expense') return;
		if (!categoryId) return;
		const selected = categories.find((cat) => cat.id === categoryId);
		if (selected && selected.type !== type) {
			categoryId = '';
		}
	});

	const kindOptions = $derived([
		{ value: '', label: $_('transactions.filter.all') },
		{ value: 'manual', label: $_('transactions.filters.actual') },
		{ value: 'future', label: $_('transactions.filter.planned') }
	]);

	const merchantOptions = $derived([
		{ value: '', label: $_('transactions.filters.allMerchants') },
		...scopedMerchants.map((m) => ({
			value: m.id,
			label: m.name,
			icon: { type: 'category' as const, icon: m.icon || 'default' }
		}))
	]);

	const tagOptions = $derived([
		{ value: '', label: $_('transactions.filters.allTags') },
		...scopedTags.map((t) => ({ value: t.id, label: t.name }))
	]);
</script>

<FilterPanel>
	<div class="filter-panel-body grid items-end gap-3 sm:grid-cols-2 lg:grid-cols-4 md:mt-0 mt-3">
		<DateTimePicker
			id="tx-filter-from"
			label={$_('transactions.filters.from')}
			bind:value={fromLocal}
			{...dateOnlyPicker}
			usePortal
		/>
		<DateTimePicker
			id="tx-filter-to"
			label={$_('transactions.filters.to')}
			bind:value={toLocal}
			{...dateOnlyPicker}
			usePortal
		/>

		{#if showType}
			<Select
				id="tx-filter-type"
				label={$_('transactions.filters.type')}
				bind:value={type}
				options={typeOptions}
				usePortal
			/>
		{/if}

		{#if showWallet}
			<Select
				id="tx-filter-wallet"
				label={$_('transactions.filters.wallet')}
				bind:value={walletId}
				options={walletOptions}
				usePortal
			/>
		{/if}

		{#if showCategory}
			<Select
				id="tx-filter-category"
				label={$_('transactions.filters.category')}
				bind:value={categoryId}
				options={categoryOptions}
				usePortal
			/>
		{/if}

		{#if showKind}
			<Select
				id="tx-filter-kind"
				label={$_('transactions.filters.kind')}
				bind:value={kind}
				options={kindOptions}
				usePortal
			/>
		{/if}

		<Select
			id="tx-filter-shop"
			label={$_('transactions.filters.shop')}
			bind:value={shopId}
			options={merchantOptions}
			usePortal
			searchable
			searchPlaceholder={$_('common.searchPlaceholder')}
			emptyLabel={$_('common.notFound')}
		/>

		<Select
			id="tx-filter-tag"
			label={$_('transactions.filters.tag')}
			bind:value={tagId}
			options={tagOptions}
			usePortal
			searchable
			searchPlaceholder={$_('common.searchPlaceholder')}
			emptyLabel={$_('common.notFound')}
		/>

		<label
			class={`space-y-1 sm:col-span-2 ${expandSearchToEnd ? 'lg:col-span-3' : 'lg:col-span-2'}`}
		>
			<span class="text-xs" style:color="var(--text-muted)"
				>{$_('transactions.filters.search')}</span
			>
			<input id="tx-filter-search" class="input w-full" bind:value={search} />
		</label>

		<div class="flex items-end gap-2 sm:col-span-2 lg:col-span-2">
			<button type="button" class="btn-ghost min-h-11" onclick={onreset}
				>{$_('transactions.filters.reset')}</button
			>
		</div>
	</div>
</FilterPanel>
