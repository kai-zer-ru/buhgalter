<script lang="ts">
	import { untrack } from 'svelte';
	import { _ } from 'svelte-i18n';
	import {
		createTransaction,
		updateTransaction,
		evaluateCategoryRules,
		listWallets,
		listCategories,
		listSubcategories,
		listMerchants,
		listTags,
		listCredits,
		addCreditPayment,
		type Wallet,
		type Category,
		type Credit,
		type Subcategory,
		type Shop,
		type Tag,
		type TagRef,
		type Transaction
	} from '$lib/api/client';
	import { fromDatetimeLocalValue, nowDatetimeLocal, toDatetimeLocalValue } from '$lib/dates';
	import { buildDatetimeLocal, parseDatetimeLocal } from '$lib/datetime-picker';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import {
		operationDatetimePickerCreate,
		operationDatetimePickerEdit
	} from '$lib/datetime-picker-standards';
	import FieldHint from '$lib/components/FieldHint.svelte';
	import ModalShell from '$lib/components/ModalShell.svelte';
	import Combobox from '$lib/components/Combobox.svelte';
	import MoneyInput from '$lib/components/MoneyInput.svelte';
	import Select from '$lib/components/Select.svelte';
	import { defaultWalletId } from '$lib/wallets';
	import { creditCardExpenseWarning, isCreditCard } from '$lib/credit-card';
	import { formatMoneyForInput, fromCents, toAPIAmount, toCents } from '$lib/money';
	import {
		walletSelectOptions,
		categorySelectOptions,
		subcategorySelectOptions
	} from '$lib/select-options';
	import { toast } from '$lib/toast';
	import { user } from '$lib/stores/auth';
	import { matchRefByName, refsForWallet, remapRefIds } from '$lib/family/refs-for-wallet';

	function isCreditsExpenseCategory(cat: Category | undefined): boolean {
		return Boolean(cat?.is_system && cat.name === 'Кредиты');
	}

	type Props = {
		open: boolean;
		walletId?: string;
		defaultType?: 'expense' | 'income';
		transaction?: Transaction | null;
		repeatFrom?: Transaction | null;
		onclose: () => void;
		onsaved: () => void;
		onsavedTx?: (tx: Transaction) => void;
	};

	let {
		open = $bindable(),
		walletId = '',
		defaultType = 'expense',
		transaction = null,
		repeatFrom = null,
		onclose,
		onsaved,
		onsavedTx
	}: Props = $props();

	let txType = $state<'expense' | 'income'>('expense');
	let amount = $state('');
	let selectedWallet = $state('');
	let categoryId = $state('');
	let subcategoryId = $state('');
	let subcategoryQuery = $state('');
	let creditId = $state('');
	let activeCredits = $state<Credit[]>([]);
	let shopId = $state('');
	let merchantQuery = $state('');
	let selectedTags = $state<TagRef[]>([]);
	let tagInput = $state('');
	let description = $state('');
	let dateTimeValue = $state('');
	let wallets = $state<Wallet[]>([]);
	let categories = $state<Category[]>([]);
	let subcategories = $state<Subcategory[]>([]);
	let shops = $state<Shop[]>([]);
	let allTags = $state<Tag[]>([]);
	let saving = $state(false);
	let optionalDetailsOpen = $state(false);
	let timeExpanded = $state(false);
	let timeInput = $state('');
	let ruleHint = $state('');
	let scopeHint = $state('');
	let evaluateTimer: ReturnType<typeof setTimeout> | undefined;

	const tz = $derived($user?.timezone ?? 'Europe/Moscow');
	const editing = $derived(!!transaction);

	const walletOptions = $derived(walletSelectOptions(wallets));
	const selectedAcc = $derived(wallets.find((acc) => acc.id === selectedWallet));
	const scopedCategories = $derived(refsForWallet(selectedAcc, categories));
	const scopedMerchants = $derived(refsForWallet(selectedAcc, shops));
	const scopedTags = $derived(refsForWallet(selectedAcc, allTags));
	const pickableCategories = $derived.by(() => {
		const userCats = scopedCategories.filter((cat) => !cat.is_system);
		const creditsCat = scopedCategories.find((cat) => isCreditsExpenseCategory(cat));
		let list = userCats;
		if (txType === 'expense' && creditsCat && !editing) {
			list = [...userCats, creditsCat];
		}
		if ((!editing && !repeatFrom) || !categoryId) return list;
		const current = categories.find((cat) => cat.id === categoryId);
		if (current?.is_system && !list.some((cat) => cat.id === categoryId)) {
			return [...list, current];
		}
		return list;
	});
	const categoryOptions = $derived(categorySelectOptions(pickableCategories));
	const selectedCategory = $derived(categories.find((c) => c.id === categoryId));
	const isCreditPaymentMode = $derived(
		!editing && txType === 'expense' && isCreditsExpenseCategory(selectedCategory)
	);
	const subcategoryOptions = $derived(subcategorySelectOptions(subcategories));
	const creditOptions = $derived(
		activeCredits.map((c) => ({
			value: c.id,
			label: c.name?.trim() || $_('credits.unnamed')
		}))
	);
	const merchantOptions = $derived(
		scopedMerchants.map((m) => ({
			value: m.id,
			label: m.name,
			keywords: m.aliases ?? [],
			icon: { type: 'category' as const, icon: m.icon || 'default' }
		}))
	);
	const newSubcategoryName = $derived(subcategoryId ? '' : subcategoryQuery.trim());
	const newShopName = $derived(shopId ? '' : merchantQuery.trim());

	$effect(() => {
		const p = parseDatetimeLocal(dateTimeValue);
		if (!p) return;
		const next = `${String(p.hour).padStart(2, '0')}:${String(p.minute).padStart(2, '0')}`;
		if (untrack(() => timeInput) !== next) timeInput = next;
	});

	const tagSuggestions = $derived.by(() => {
		const q = tagInput.trim().toLowerCase();
		const selected = new Set(selectedTags.map((t) => t.name.toLowerCase()));
		return scopedTags
			.filter((t) => !selected.has(t.name.toLowerCase()))
			.filter((t) => !q || t.name.toLowerCase().includes(q))
			.slice(0, 8);
	});

	const isFuture = $derived.by(() => {
		if (!dateTimeValue) return false;
		try {
			return (
				fromDatetimeLocalValue(dateTimeValue, tz) > fromDatetimeLocalValue(nowDatetimeLocal(tz), tz)
			);
		} catch {
			return false;
		}
	});

	const selectedWalletRow = $derived(wallets.find((a) => a.id === selectedWallet));
	const creditCardNegativeWarning = $derived.by(() => {
		if (txType !== 'expense' || !selectedWalletRow || !isCreditCard(selectedWalletRow)) {
			return false;
		}
		const kopecks = toCents(amount);
		if (!kopecks || kopecks <= 0) return false;
		return creditCardExpenseWarning(selectedWalletRow.balance, kopecks);
	});

	$effect(() => {
		if (!open) return;
		// Capture props as deps; run init untracked so its $state writes / tz reads
		// cannot re-enter this effect (effect_update_depth_exceeded on edit/repeat).
		const editSource = transaction;
		const repeatSource = repeatFrom;
		const createType = defaultType;
		void untrack(() => init(editSource, repeatSource, createType));
	});

	async function init(
		editSource: Transaction | null,
		repeatSource: Transaction | null,
		createType: 'expense' | 'income'
	) {
		if (editSource) {
			txType = editSource.type === 'income' ? 'income' : 'expense';
			amount = formatMoneyForInput(editSource.amount_display);
			selectedWallet = editSource.wallet_id;
			categoryId = editSource.category_id ?? '';
			subcategoryId = editSource.subcategory_id ?? '';
			subcategoryQuery = editSource.subcategory_name ?? '';
			shopId = editSource.shop_id ?? '';
			merchantQuery = editSource.shop_name ?? '';
			selectedTags = [...(editSource.tags ?? [])];
			tagInput = '';
			description = editSource.description ?? '';
			dateTimeValue = toDatetimeLocalValue(
				editSource.transaction_date,
				untrack(() => tz)
			);
			timeExpanded = false;
			optionalDetailsOpen = Boolean(shopId || selectedTags.length || description.trim());
		} else if (repeatSource) {
			txType = repeatSource.type === 'income' ? 'income' : 'expense';
			amount = formatMoneyForInput(repeatSource.amount_display);
			selectedWallet = repeatSource.wallet_id;
			categoryId = repeatSource.category_id ?? '';
			subcategoryId = repeatSource.subcategory_id ?? '';
			subcategoryQuery = repeatSource.subcategory_name ?? '';
			shopId = repeatSource.shop_id ?? '';
			merchantQuery = repeatSource.shop_name ?? '';
			selectedTags = [...(repeatSource.tags ?? [])];
			tagInput = '';
			description = repeatSource.description ?? '';
			dateTimeValue = nowDatetimeLocal(untrack(() => tz));
			timeExpanded = false;
			optionalDetailsOpen = Boolean(shopId || selectedTags.length || description.trim());
		} else {
			txType = createType;
			amount = '';
			selectedWallet = '';
			categoryId = '';
			subcategoryId = '';
			subcategoryQuery = '';
			shopId = '';
			merchantQuery = '';
			timeExpanded = false;
			optionalDetailsOpen = false;
			selectedTags = [];
			tagInput = '';
			description = '';
			dateTimeValue = nowDatetimeLocal(untrack(() => tz));
		}
		wallets = (await listWallets('active').catch(() => [] as Wallet[])) ?? [];
		if (!editSource && !repeatSource) {
			selectedWallet = defaultWalletId(wallets, walletId);
		}
		const [merchantsRes, tagsRes] = await Promise.allSettled([listMerchants(), listTags()]);
		shops = merchantsRes.status === 'fulfilled' ? merchantsRes.value : [];
		allTags = tagsRes.status === 'fulfilled' ? tagsRes.value : [];
		try {
			await loadCategories();
		} catch {
			categories = [];
			subcategories = [];
		}
		if (!editSource) scheduleRuleEvaluate();
	}

	async function loadCategories() {
		try {
			categories = await listCategories(txType);
		} catch {
			categories = [];
		}
		const selectable = pickableCategories;
		if (!categoryId && selectable.length) {
			categoryId = selectable.find((c) => c.is_primary)?.id ?? selectable[0].id;
		}
		if (categoryId && !categories.some((c) => c.id === categoryId)) {
			categoryId = selectable.find((c) => c.is_primary)?.id ?? selectable[0]?.id ?? '';
		}
		const cat = categories.find((c) => c.id === categoryId);
		if (!editing && txType === 'expense' && isCreditsExpenseCategory(cat)) {
			subcategories = [];
			creditId = '';
			try {
				activeCredits = await listCredits({ status: 'active' });
			} catch {
				activeCredits = [];
			}
			return;
		}
		activeCredits = [];
		creditId = '';
		if (categoryId) {
			subcategories = await listSubcategories(categoryId);
		} else {
			subcategories = [];
		}
	}

	function clearOptionalDetails() {
		shopId = '';
		merchantQuery = '';
		selectedTags = [];
		tagInput = '';
		description = '';
		optionalDetailsOpen = false;
	}

	function scheduleRuleEvaluate() {
		if (editing) return;
		if (evaluateTimer) clearTimeout(evaluateTimer);
		evaluateTimer = setTimeout(() => void runRuleEvaluate(), 350);
	}

	async function runRuleEvaluate() {
		if (!open || editing) return;
		try {
			const res = await evaluateCategoryRules({
				description: description.trim() || undefined,
				category_id: categoryId || undefined,
				subcategory_id: subcategoryId || undefined
			});
			if (
				res.wallet_suggestion?.wallet_id &&
				wallets.some((a) => a.id === res.wallet_suggestion!.wallet_id)
			) {
				selectedWallet = res.wallet_suggestion.wallet_id;
			}
			if (res.text_matches.length === 1 && !categoryId) {
				categoryId = res.text_matches[0].category_id;
				if (res.text_matches[0].subcategory_id) {
					subcategoryId = res.text_matches[0].subcategory_id;
				}
				await onCategoryChange();
				ruleHint = $_('categoryRules.hintApplied');
			} else if (res.text_matches.length > 1) {
				ruleHint = $_('categoryRules.hintAmbiguous');
			} else {
				ruleHint = '';
			}
		} catch {
			ruleHint = '';
		}
	}

	async function onCategoryChange() {
		creditId = '';
		activeCredits = [];
		subcategoryId = '';
		subcategoryQuery = '';
		const cat = categories.find((c) => c.id === categoryId);
		if (!editing && txType === 'expense' && isCreditsExpenseCategory(cat)) {
			subcategories = [];
			clearOptionalDetails();
			try {
				activeCredits = await listCredits({ status: 'active' });
			} catch {
				activeCredits = [];
			}
			return;
		}
		subcategories = categoryId ? await listSubcategories(categoryId) : [];
		scheduleRuleEvaluate();
	}

	async function onWalletChange() {
		const acc = wallets.find((a) => a.id === selectedWallet);
		const nextCats = refsForWallet(acc, categories);
		const currentCat = categories.find((c) => c.id === categoryId);
		const matchedCat = matchRefByName(currentCat, nextCats);
		const hints: string[] = [];
		if (currentCat && !matchedCat) {
			hints.push($_('refs.reset.category'));
			categoryId = nextCats.find((c) => c.is_primary && !c.is_system)?.id ?? nextCats[0]?.id ?? '';
			await onCategoryChange();
		} else if (matchedCat && matchedCat.id !== categoryId) {
			categoryId = matchedCat.id;
			await onCategoryChange();
		}
		const currentMerchant = shops.find((m) => m.id === shopId);
		const nextMerchants = refsForWallet(acc, shops);
		const matchedMerchant = matchRefByName(currentMerchant, nextMerchants);
		if (currentMerchant && !matchedMerchant) {
			hints.push($_('refs.reset.shop'));
			shopId = '';
			merchantQuery = '';
		} else if (matchedMerchant) {
			shopId = matchedMerchant.id;
			merchantQuery = matchedMerchant.name;
		}
		const remappedTags = remapRefIds(selectedTags, refsForWallet(acc, allTags));
		if (remappedTags.dropped) hints.push($_('refs.reset.tags'));
		selectedTags = remappedTags.next;
		scopeHint = hints.join(' ');
	}

	function onCreditChange() {
		const credit = activeCredits.find((c) => c.id === creditId);
		if (!credit) return;
		if (credit.next_payment_amount != null && credit.next_payment_amount > 0) {
			amount = formatMoneyForInput(fromCents(credit.next_payment_amount));
		} else if (credit.monthly_payment > 0) {
			amount = formatMoneyForInput(fromCents(credit.monthly_payment));
		}
		if (credit.next_payment_date) {
			dateTimeValue = toDatetimeLocalValue(credit.next_payment_date, tz);
		}
		if (credit.debit_wallet_id && wallets.some((a) => a.id === credit.debit_wallet_id)) {
			selectedWallet = credit.debit_wallet_id;
		}
	}

	function applyOperationTime() {
		timeExpanded = true;
		const p = parseDatetimeLocal(dateTimeValue);
		if (!p) return;
		const [h, m] = (timeInput || '00:00').split(':').map(Number);
		dateTimeValue = buildDatetimeLocal(p.year, p.month, p.day, h || 0, m || 0);
	}

	async function save(e: Event) {
		e.preventDefault();
		saving = true;
		try {
			if (isCreditPaymentMode) {
				if (!creditId) {
					toast.error($_('credits.error.pickCredit'));
					return;
				}
				await addCreditPayment(creditId, {
					amount: toAPIAmount(amount),
					payment_date: fromDatetimeLocalValue(dateTimeValue, tz),
					wallet_id: selectedWallet || undefined
				});
				open = false;
				toast($_('common.saved'));
				onsaved();
				return;
			}
			const tagIds = selectedTags.filter((t) => t.id).map((t) => t.id);
			const tagNames = selectedTags.filter((t) => !t.id).map((t) => t.name);
			const payload = {
				wallet_id: selectedWallet,
				type: txType,
				amount: toAPIAmount(amount),
				description: description || undefined,
				category_id: categoryId || undefined,
				subcategory_id: newSubcategoryName ? undefined : subcategoryId || undefined,
				subcategory_name: newSubcategoryName || undefined,
				shop_id: newShopName ? undefined : shopId || undefined,
				shop_name: newShopName || undefined,
				tag_ids: tagIds,
				tag_names: tagNames,
				transaction_date: fromDatetimeLocalValue(dateTimeValue, tz)
			};
			let saved: Transaction;
			if (transaction) {
				saved = await updateTransaction(transaction.id, payload);
			} else {
				saved = await createTransaction(payload);
			}
			open = false;
			toast($_('common.saved'));
			onsavedTx?.(saved);
			onsaved();
		} catch (err) {
			toast.fromError(err);
		} finally {
			saving = false;
		}
	}

	function close() {
		open = false;
		onclose();
	}

	function addTag(name: string, id = '') {
		const trimmed = name.trim();
		if (!trimmed) return;
		if (selectedTags.some((t) => t.name.toLowerCase() === trimmed.toLowerCase())) {
			tagInput = '';
			return;
		}
		selectedTags = [...selectedTags, { id, name: trimmed }];
		tagInput = '';
	}

	function removeTag(name: string) {
		selectedTags = selectedTags.filter((t) => t.name !== name);
	}

	function onTagKeydown(e: KeyboardEvent) {
		if (e.key === 'Enter') {
			e.preventDefault();
			const match = tagSuggestions.find(
				(t) => t.name.toLowerCase() === tagInput.trim().toLowerCase()
			);
			if (match) addTag(match.name, match.id);
			else addTag(tagInput);
		}
	}
</script>

<ModalShell
	bind:open
	title={editing
		? $_('transactions.edit')
		: txType === 'expense'
			? $_('transactions.type.expense')
			: $_('transactions.type.income')}
	onclose={close}
>
	<form id="tx-form" class="space-y-4" onsubmit={save}>
		{#if editing}
			<p class="text-sm font-medium">
				{txType === 'expense' ? $_('transactions.type.expense') : $_('transactions.type.income')}
			</p>
		{/if}

		<Select
			id="tx-wallet"
			label={$_('transactions.field.wallet')}
			bind:value={selectedWallet}
			options={walletOptions}
			usePortal
			onchange={() => void onWalletChange()}
		/>
		{#if scopeHint}
			<p class="text-sm" style:color="var(--text-muted)">{scopeHint}</p>
		{/if}

		<Select
			id="tx-category"
			label={$_('transactions.field.category')}
			bind:value={categoryId}
			options={categoryOptions}
			usePortal
			onchange={() => void onCategoryChange()}
		/>
		{#if ruleHint}
			<p class="text-sm" style:color="var(--primary)">{ruleHint}</p>
		{/if}

		<div>
			{#if isCreditPaymentMode}
				<Select
					id="tx-credit"
					label={$_('credits.field.credit')}
					bind:value={creditId}
					options={creditOptions}
					usePortal
					onchange={onCreditChange}
				/>
				{#if activeCredits.length === 0}
					<p class="text-sm" style:color="var(--text-muted)">{$_('credits.empty')}</p>
				{/if}
			{:else}
				<Combobox
					id="tx-sub"
					label={$_('transactions.field.subcategory')}
					bind:value={subcategoryId}
					bind:query={subcategoryQuery}
					options={subcategoryOptions}
					usePortal
					allowCreate
					onchange={() => scheduleRuleEvaluate()}
					placeholder={$_('transactions.field.newSubcategory')}
					createLabel={$_('transactions.field.createNamed', {
						values: { name: subcategoryQuery.trim() || '…' }
					})}
					emptyLabel={$_('common.notFound')}
				/>
			{/if}

			<div>
				<label class="mb-1 block text-sm font-medium" for="tx-amount"
					>{$_('transactions.field.amount')}</label
				>
				<MoneyInput id="tx-amount" bind:value={amount} required />
			</div>

			<DateTimePicker
				id="tx-date"
				label={$_('transactions.field.dateOnly')}
				bind:value={dateTimeValue}
				bind:timeExpanded
				showOptionalTimeUI={false}
				{...editing ? operationDatetimePickerEdit : operationDatetimePickerCreate}
				usePortal
				required
			/>
			{#if isFuture}
				<div class="space-y-1">
					<p class="text-sm" style:color="var(--primary)">📅 {$_('transactions.planned')}</p>
					<FieldHint text={$_('transactions.field.plannedHint')} />
				</div>
			{/if}

			{#snippet timeField()}
				<div>
					<label class="mb-1 block text-sm font-medium" for="tx-time"
						>{$_('transactions.field.timeOptional')}</label
					>
					<input
						id="tx-time"
						type="time"
						class="input w-full"
						bind:value={timeInput}
						onchange={applyOperationTime}
					/>
					<FieldHint text={$_('transactions.field.timeHint')} />
				</div>
			{/snippet}

			{#if isCreditPaymentMode}
				{@render timeField()}
			{:else}
				<details bind:open={optionalDetailsOpen}>
					<summary class="cursor-pointer text-sm" style:color="var(--text-muted)">
						{$_('transactions.field.optionalDetails')}
					</summary>
					<div class="mt-3 space-y-4">
						{@render timeField()}

						<div>
							<label class="mb-1 block text-sm font-medium" for="tx-desc"
								>{$_('transactions.field.description')}</label
							>
							<input
								id="tx-desc"
								class="input w-full"
								bind:value={description}
								oninput={() => scheduleRuleEvaluate()}
							/>
						</div>

						<Combobox
							id="tx-shop"
							label={$_('transactions.field.shop')}
							bind:value={shopId}
							bind:query={merchantQuery}
							options={merchantOptions}
							usePortal
							allowCreate
							placeholder={$_('transactions.field.newMerchant')}
							createLabel={$_('transactions.field.createNamed', {
								values: { name: merchantQuery.trim() || '…' }
							})}
							emptyLabel={$_('common.notFound')}
						/>

						<div>
							<span class="mb-1 block text-sm font-medium">{$_('transactions.field.tags')}</span>
							{#if selectedTags.length}
								<div class="mb-2 flex flex-wrap gap-2">
									{#each selectedTags as t (t.name)}
										<button
											type="button"
											class="rounded-md px-2 py-1 text-sm"
											style:background="var(--surface-2)"
											onclick={() => removeTag(t.name)}
										>
											{t.name} ×
										</button>
									{/each}
								</div>
							{/if}
							<input
								id="tx-tags"
								class="input w-full"
								placeholder={$_('transactions.field.tagsHint')}
								bind:value={tagInput}
								onkeydown={onTagKeydown}
							/>
							{#if tagInput.trim() && tagSuggestions.length}
								<ul
									class="mt-1 max-h-40 overflow-auto rounded-md border text-sm"
									style:border-color="var(--border)"
								>
									{#each tagSuggestions as sug (sug.id)}
										<li>
											<button
												type="button"
												class="block w-full px-3 py-2 text-left hover:opacity-80"
												onclick={() => addTag(sug.name, sug.id)}
											>
												{sug.name}
											</button>
										</li>
									{/each}
								</ul>
							{/if}
						</div>
					</div>
				</details>
			{/if}

			{#if creditCardNegativeWarning}
				<p class="text-sm" style:color="var(--warning)">
					{$_('wallets.creditCard.negativeBalance')}
				</p>
			{/if}
		</div>
	</form>

	{#snippet footer()}
		<button type="button" class="btn-ghost" onclick={close}>{$_('common.cancel')}</button>
		<button type="submit" form="tx-form" class="btn-primary" disabled={saving}>
			{saving ? $_('common.loading') : $_('common.save')}
		</button>
	{/snippet}
</ModalShell>
