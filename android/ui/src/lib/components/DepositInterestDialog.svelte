<script lang="ts">
	import { _ } from 'svelte-i18n';
	import { previewDepositInterest, postDepositInterest } from '$lib/api/client';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import ModalShell from '$lib/components/ModalShell.svelte';
	import MoneyDisplay from '$lib/components/MoneyDisplay.svelte';
	import { todayDateLocal } from '$lib/dates';
	import { dateOnlyPicker } from '$lib/datetime-picker-standards';
	import { calendarDateFromPicker, pickerValueFromCalendarDate } from '$lib/deposit';
	import { isNetworkOnline } from '$lib/offline/network';
	import { toast } from '$lib/toast';

	let {
		open,
		walletId,
		openedOn,
		timezone,
		currency,
		onclose,
		onposted
	}: {
		open: boolean;
		walletId: string;
		openedOn: string;
		timezone: string;
		currency: string;
		onclose: () => void;
		onposted: () => void | Promise<void>;
	} = $props();

	let fromValue = $state('');
	let toValue = $state('');
	let previewCents = $state<number | null>(null);
	let busy = $state(false);
	let wasOpen = $state(false);

	$effect(() => {
		if (open && !wasOpen) {
			fromValue = pickerValueFromCalendarDate(openedOn);
			toValue = todayDateLocal(timezone);
			previewCents = null;
		}
		wasOpen = open;
	});

	const canSubmit = $derived(
		Boolean(calendarDateFromPicker(fromValue) && calendarDateFromPicker(toValue))
	);

	async function preview() {
		if (!canSubmit) return;
		if (!(await isNetworkOnline())) {
			toast.error($_('common.error'));
			return;
		}
		busy = true;
		try {
			const res = await previewDepositInterest(
				walletId,
				calendarDateFromPicker(fromValue),
				calendarDateFromPicker(toValue)
			);
			previewCents = res.calculated_amount;
		} catch (err) {
			toast.fromError(err);
		} finally {
			busy = false;
		}
	}

	async function post() {
		if (!canSubmit) return;
		if (!(await isNetworkOnline())) {
			toast.error($_('common.error'));
			return;
		}
		busy = true;
		try {
			await postDepositInterest(
				walletId,
				calendarDateFromPicker(fromValue),
				calendarDateFromPicker(toValue)
			);
			await onposted();
			toast($_('common.saved'));
			onclose();
		} catch (err) {
			toast.fromError(err);
		} finally {
			busy = false;
		}
	}
</script>

<ModalShell {open} title={$_('wallets.deposit.addInterest')} maxWidth="max-w-md" {onclose}>
	<div class="space-y-3">
		<DateTimePicker
			id="deposit-interest-from"
			label={$_('wallets.deposit.from')}
			bind:value={fromValue}
			{...dateOnlyPicker}
			usePortal
			required
		/>
		<DateTimePicker
			id="deposit-interest-to"
			label={$_('wallets.deposit.to')}
			bind:value={toValue}
			{...dateOnlyPicker}
			usePortal
			required
		/>
		{#if previewCents !== null}
			<p class="text-sm">
				{$_('wallets.deposit.calculated')}:
				<MoneyDisplay cents={previewCents} {currency} />
			</p>
		{/if}
	</div>
	{#snippet footer()}
		<button type="button" class="btn-ghost" disabled={busy} onclick={onclose}>
			{$_('common.cancel')}
		</button>
		<button type="button" class="btn-ghost" disabled={busy || !canSubmit} onclick={preview}>
			{$_('wallets.deposit.preview')}
		</button>
		<button type="button" class="btn-primary" disabled={busy || !canSubmit} onclick={post}>
			{busy ? $_('common.loading') : $_('wallets.deposit.post')}
		</button>
	{/snippet}
</ModalShell>
