<script lang="ts">
	import { untrack } from 'svelte';
	import { _ } from 'svelte-i18n';
	import { listWallets, type Wallet, type Transaction } from '$lib/api/client';
	import { createTransfer, updateTransfer } from '$lib/offline/transactions-api';
	import { applyOutboxToWallets } from '$lib/offline/local-state';
	import { outboxTick } from '$lib/offline/store';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import {
		operationDatetimePickerCreate,
		operationDatetimePickerEdit
	} from '$lib/datetime-picker-standards';
	import FormPageShell from '$lib/components/FormPageShell.svelte';
	import ModalShell from '$lib/components/ModalShell.svelte';
	import MoneyInput from '$lib/components/MoneyInput.svelte';
	import Select from '$lib/components/Select.svelte';
	import { defaultWalletId } from '$lib/wallets';
	import { maxCreditCardPaymentKopecks, resolvePaymentWalletId } from '$lib/credit-card';
	import { fromDatetimeLocalValue, nowDatetimeLocal, toDatetimeLocalValue } from '$lib/dates';
	import { formatTransferRate } from '$lib/finance';
	import { formatMoneyForInput, fromCents, toAPIAmount, toCents } from '$lib/money';
	import { transferWalletIds, transferGroupLegs, transferOutLeg } from '$lib/transaction-display';
	import { pickOtherWalletId, transferWalletOptions } from '$lib/transfer-wallets';
	import { toast } from '$lib/toast';
	import { user } from '$lib/stores/auth';

	type CreatePrefill = {
		fromWalletId?: string;
		toWalletId?: string;
		amount?: string;
		description?: string;
		occurredAt?: string;
	};

	type Props = {
		variant?: 'modal' | 'page';
		open?: boolean;
		backHref?: string;
		walletId?: string;
		creditCardPay?: Wallet | null;
		editTx?: Transaction | null;
		repeatFrom?: Transaction | null;
		siblings?: Transaction[];
		/** Prefill from bank-notification drafts (transfer between own wallets). */
		createPrefill?: CreatePrefill | null;
		onclose: () => void;
		onsaved: () => void;
	};

	let {
		variant = 'modal',
		open = $bindable(false),
		backHref = '/',
		walletId = '',
		creditCardPay = null,
		editTx = null,
		repeatFrom = null,
		siblings = [],
		createPrefill = null,
		onclose,
		onsaved
	}: Props = $props();

	let fromWallet = $state('');
	let toWallet = $state('');
	let amount = $state('');
	let toAmount = $state('');
	let commission = $state('');
	let description = $state('');
	let dateTimeValue = $state('');
	let wallets = $state<Wallet[]>([]);
	let walletsBase = $state<Wallet[]>([]);
	let saving = $state(false);
	let groupId = $state('');
	let formInitialized = $state(false);

	const tz = $derived($user?.timezone ?? 'Europe/Moscow');
	const editing = $derived(Boolean(groupId));

	$effect(() => {
		void $outboxTick;
		wallets = applyOutboxToWallets(walletsBase, tz);
	});
	const fromAcc = $derived(wallets.find((a) => a.id === fromWallet));
	const toAcc = $derived(wallets.find((a) => a.id === toWallet));
	const isFx = $derived(
		Boolean(fromAcc?.currency && toAcc?.currency && fromAcc.currency !== toAcc.currency)
	);
	const transferRate = $derived(formatTransferRate(toCents(amount), toCents(toAmount)));
	const fxIncomplete = $derived(isFx && !toAmount.trim());
	const canFullBalance = $derived(Boolean(fromAcc && fromAcc.balance > 0 && !editing));
	const fromWalletOptions = $derived(
		creditCardPay
			? transferWalletOptions(
					wallets.filter((a) => a.type !== 'credit_card'),
					toWallet
				)
			: transferWalletOptions(wallets, toWallet)
	);
	const toWalletOptions = $derived(transferWalletOptions(wallets, fromWallet));
	const payMode = $derived(Boolean(creditCardPay && !editing));
	const accruedWarn = $derived.by(() => {
		const day = dateTimeValue.slice(0, 10);
		if (!day) return false;
		for (const acc of [fromAcc, toAcc]) {
			for (const range of acc?.deposit?.accrued_ranges ?? []) {
				if (day >= range.from && day <= range.to) return true;
			}
		}
		return false;
	});
	const maxPayKopecks = $derived(creditCardPay ? maxCreditCardPaymentKopecks(creditCardPay) : null);
	const canFullLimit = $derived(payMode && maxPayKopecks != null && maxPayKopecks > 0);

	$effect(() => {
		if (variant === 'modal' && !open) return;
		const editSource = editTx;
		const repeatSource = repeatFrom;
		const related = siblings;
		const contextWalletId = walletId;
		const payCard = creditCardPay;
		const prefill = createPrefill;
		void untrack(() => init(editSource, repeatSource, related, contextWalletId, payCard, prefill));
	});

	$effect(() => {
		if (variant === 'modal' && !open) return;
		if (!fromWallet || !toWallet || fromWallet !== toWallet) return;
		const next = pickOtherWalletId(wallets, fromWallet);
		if (next && next !== toWallet) toWallet = next;
	});

	function applyCreatePrefill(
		prefill: CreatePrefill,
		list: Wallet[],
		contextWalletId: string
	): void {
		const has = (id: string | undefined) => Boolean(id) && list.some((a) => a.id === id);
		if (!prefill.fromWalletId && has(prefill.toWalletId)) {
			toWallet = prefill.toWalletId ?? '';
			fromWallet = pickOtherWalletId(list, toWallet);
			return;
		}
		fromWallet = has(prefill.fromWalletId)
			? (prefill.fromWalletId ?? '')
			: defaultWalletId(list, contextWalletId);
		if (has(prefill.toWalletId) && prefill.toWalletId !== fromWallet) {
			toWallet = prefill.toWalletId ?? '';
		} else {
			toWallet = pickOtherWalletId(list, fromWallet);
		}
	}

	async function init(
		editSource: Transaction | null | undefined,
		repeatSource: Transaction | null | undefined,
		related: Transaction[],
		contextWalletId: string,
		payCard: Wallet | null | undefined,
		prefill: CreatePrefill | null
	) {
		const preserveSelection =
			formInitialized &&
			!editSource?.transfer_group_id &&
			repeatSource?.type !== 'transfer' &&
			!prefill;
		const savedFrom = preserveSelection ? fromWallet : '';
		const savedTo = preserveSelection ? toWallet : '';
		if (editSource?.transfer_group_id) {
			const legs = transferGroupLegs(editSource, related);
			const metaLeg = legs.length >= 2 ? transferOutLeg(editSource, legs) : editSource;
			const commissionValue =
				metaLeg.commission_display ??
				editSource.commission_display ??
				legs.find((leg) => leg.type === 'expense')?.amount_display ??
				'';
			const { fromWalletId, toWalletId } = transferWalletIds(editSource, related);
			groupId = editSource.transfer_group_id;
			fromWallet = fromWalletId;
			toWallet = toWalletId;
			amount = formatMoneyForInput(metaLeg.amount_display);
			commission = formatMoneyForInput(commissionValue);
			description = metaLeg.description ?? '';
			dateTimeValue = toDatetimeLocalValue(metaLeg.transaction_date, tz);
			toAmount = '';
		} else if (repeatSource?.type === 'transfer') {
			const legs = transferGroupLegs(repeatSource, related);
			const metaLeg = legs.length >= 2 ? transferOutLeg(repeatSource, legs) : repeatSource;
			const commissionValue =
				metaLeg.commission_display ??
				repeatSource.commission_display ??
				legs.find((leg) => leg.type === 'expense')?.amount_display ??
				'';
			const { fromWalletId, toWalletId } = transferWalletIds(repeatSource, related);
			groupId = '';
			fromWallet = fromWalletId;
			toWallet = toWalletId;
			amount = formatMoneyForInput(metaLeg.amount_display);
			commission = formatMoneyForInput(commissionValue);
			description = metaLeg.description ?? '';
			dateTimeValue = nowDatetimeLocal(tz);
			toAmount = '';
		} else if (!preserveSelection) {
			groupId = '';
			fromWallet = '';
			toWallet = '';
			amount = prefill?.amount ? formatMoneyForInput(prefill.amount) : '';
			toAmount = '';
			commission = '';
			description = prefill?.description ?? '';
			if (prefill?.occurredAt) {
				try {
					dateTimeValue = toDatetimeLocalValue(prefill.occurredAt, tz);
				} catch {
					dateTimeValue = nowDatetimeLocal(tz);
				}
			} else {
				dateTimeValue = nowDatetimeLocal(tz);
			}
		}
		walletsBase = (await listWallets('active').catch(() => [] as Wallet[])) ?? [];
		wallets = applyOutboxToWallets(walletsBase, tz);
		if (!editSource?.transfer_group_id && repeatSource?.type !== 'transfer') {
			if (payCard) {
				fromWallet = resolvePaymentWalletId(payCard, wallets) ?? '';
				toWallet = payCard.id;
			} else if (prefill) {
				applyCreatePrefill(prefill, wallets, contextWalletId);
			} else if (!preserveSelection) {
				const from = defaultWalletId(wallets, contextWalletId);
				fromWallet = from;
				toWallet = pickOtherWalletId(wallets, from);
			} else if (savedFrom && wallets.some((a) => a.id === savedFrom)) {
				fromWallet = savedFrom;
				if (savedTo && wallets.some((a) => a.id === savedTo && a.id !== savedFrom)) {
					toWallet = savedTo;
				} else {
					toWallet = pickOtherWalletId(wallets, savedFrom);
				}
			}
		}
		const src = editSource ?? (repeatSource?.type === 'transfer' ? repeatSource : null);
		if (src) {
			const fromCur = wallets.find((a) => a.id === fromWallet)?.currency;
			const toCur = wallets.find((a) => a.id === toWallet)?.currency;
			if (fromCur && toCur && fromCur !== toCur) {
				const inLeg = transferGroupLegs(src, related).find((leg) => leg.wallet_id === toWallet);
				if (inLeg) toAmount = formatMoneyForInput(inLeg.amount_display);
			}
		}
		formInitialized = true;
	}

	async function save(e: Event) {
		e.preventDefault();
		saving = true;
		if (fxIncomplete) {
			saving = false;
			return;
		}
		const payload = {
			from_wallet_id: fromWallet,
			to_wallet_id: toWallet,
			amount: toAPIAmount(amount),
			to_amount: isFx ? toAPIAmount(toAmount) : undefined,
			commission: commission.trim() ? toAPIAmount(commission) : undefined,
			description: description || undefined,
			transaction_date: fromDatetimeLocalValue(dateTimeValue, tz)
		};
		try {
			if (groupId) {
				await updateTransfer(groupId, payload);
			} else {
				await createTransfer(payload);
			}
			if (variant === 'modal') open = false;
			toast($_('common.saved'));
			onsaved();
		} catch (err) {
			toast.fromError(err);
		} finally {
			saving = false;
		}
	}

	function fillFullBalance() {
		if (!fromAcc || fromAcc.balance <= 0) return;
		amount = fromAcc.balance_display;
	}

	function fillFullLimit() {
		if (maxPayKopecks == null || maxPayKopecks <= 0) return;
		amount = formatMoneyForInput(fromCents(maxPayKopecks));
	}

	function swapWallets() {
		const from = fromWallet;
		fromWallet = toWallet;
		toWallet = from;
	}

	function close() {
		if (variant === 'modal') open = false;
		onclose();
	}

	const pageTitle = $derived(payMode ? $_('wallets.creditCard.pay') : $_('transactions.transfer'));
</script>

{#snippet formBody()}
	<form id="transfer-form" class="space-y-4" onsubmit={save}>
		{#if payMode}
			<Select
				id="from-acc"
				label={$_('transactions.field.from')}
				bind:value={fromWallet}
				options={fromWalletOptions}
				usePortal
			/>
		{:else}
			<div class="grid grid-cols-[auto_1fr] gap-x-2 gap-y-4">
				<button
					type="button"
					class="btn-ghost col-start-1 row-start-1 row-span-2 flex h-11 w-10 shrink-0 items-center justify-center self-center"
					onclick={swapWallets}
					aria-label={$_('transfers.swap_wallets')}
					title={$_('transfers.swap_wallets')}
				>
					<svg
						xmlns="http://www.w3.org/2000/svg"
						width="20"
						height="20"
						viewBox="0 0 24 24"
						fill="none"
						stroke="currentColor"
						stroke-width="2"
						stroke-linecap="round"
						stroke-linejoin="round"
						aria-hidden="true"
					>
						<path d="M7 16V4M7 4L3 8M7 4l4 4" />
						<path d="M17 8v12M17 20l4-4M17 20l-4-4" />
					</svg>
				</button>
				<div class="col-start-2 row-start-1">
					<Select
						id="from-acc"
						label={$_('transactions.field.from')}
						bind:value={fromWallet}
						options={fromWalletOptions}
						usePortal
					/>
				</div>
				<div class="col-start-2 row-start-2">
					<Select
						id="to-acc"
						label={$_('transactions.field.to')}
						bind:value={toWallet}
						options={toWalletOptions}
						usePortal
					/>
				</div>
			</div>
		{/if}
		<div>
			<label class="mb-1 block text-sm font-medium" for="tr-amount"
				>{$_('transactions.field.amount')}</label
			>
			<MoneyInput id="tr-amount" bind:value={amount} required />
			<div class="mt-1 flex flex-wrap gap-2">
				<button
					type="button"
					class="btn-ghost text-sm"
					disabled={!canFullBalance}
					onclick={fillFullBalance}
				>
					{$_('transfers.full_balance')}
				</button>
				{#if payMode}
					<button
						type="button"
						class="btn-ghost text-sm"
						disabled={!canFullLimit}
						onclick={fillFullLimit}
					>
						{$_('wallets.creditCard.payFullLimit')}
					</button>
				{/if}
			</div>
		</div>
		{#if isFx}
			<div>
				<label class="mb-1 block text-sm font-medium" for="tr-to-amount"
					>{$_('transfers.field.toAmount')}</label
				>
				<MoneyInput id="tr-to-amount" bind:value={toAmount} required />
				{#if transferRate}
					<p class="mt-1 text-sm" style:color="var(--text-muted)">
						{$_('transfers.rate', { values: { rate: transferRate } })}
					</p>
				{/if}
			</div>
		{/if}
		<div>
			<label class="mb-1 block text-sm font-medium" for="tr-commission"
				>{$_('transfers.field.commission')}</label
			>
			<MoneyInput id="tr-commission" bind:value={commission} />
		</div>
		<div>
			<label class="mb-1 block text-sm font-medium" for="tr-desc"
				>{$_('transactions.field.description')}</label
			>
			<input id="tr-desc" class="input w-full" bind:value={description} />
		</div>
		<DateTimePicker
			id="tr-date"
			label={$_('transactions.field.dateOnly')}
			bind:value={dateTimeValue}
			{...editing ? operationDatetimePickerEdit : operationDatetimePickerCreate}
			usePortal
			required
		/>
		{#if accruedWarn}
			<p class="text-sm" style:color="var(--warning)">{$_('wallets.deposit.accruedWarn')}</p>
		{/if}
	</form>
{/snippet}

{#snippet formFooter()}
	<button type="button" class="btn-ghost" onclick={close}>{$_('common.cancel')}</button>
	<button type="submit" form="transfer-form" class="btn-primary" disabled={saving || fxIncomplete}>
		{saving ? $_('common.loading') : $_('common.save')}
	</button>
{/snippet}

{#if variant === 'page'}
	<FormPageShell title={pageTitle} {backHref} onback={close}>
		{@render formBody()}
		{#snippet footer()}
			{@render formFooter()}
		{/snippet}
	</FormPageShell>
{:else}
	<ModalShell bind:open title={pageTitle} onclose={close}>
		{@render formBody()}
		{#snippet footer()}
			{@render formFooter()}
		{/snippet}
	</ModalShell>
{/if}
