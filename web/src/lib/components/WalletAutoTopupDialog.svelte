<script lang="ts">
	import { _ } from 'svelte-i18n';
	import { listWallets, updateWallet, type Wallet } from '$lib/api/client';
	import ModalShell from '$lib/components/ModalShell.svelte';
	import MoneyInput from '$lib/components/MoneyInput.svelte';
	import Select from '$lib/components/Select.svelte';
	import ToggleSwitch from '$lib/components/ToggleSwitch.svelte';
	import {
		autoTopupSourceOptions,
		defaultAutoTopupSourceId,
		validateAutoTopupForm
	} from '$lib/wallets/auto-topup';
	import { formatMoneyForInput, toAPIAmount } from '$lib/money';
	import { toast } from '$lib/toast';

	type Props = {
		open: boolean;
		wallet: Wallet | null;
		onclose: () => void;
		onsaved: () => void;
	};

	let { open = $bindable(), wallet, onclose, onsaved }: Props = $props();

	let enabled = $state(false);
	let threshold = $state('');
	let target = $state('');
	let sourceId = $state('');
	let wallets = $state<Wallet[]>([]);
	let saving = $state(false);
	let formError = $state('');

	const sourceOptions = $derived(
		wallet ? autoTopupSourceOptions(wallets, wallet.id, wallet.currency) : []
	);

	$effect(() => {
		if (!open || !wallet) return;
		enabled = wallet.auto_topup_enabled ?? false;
		threshold = wallet.auto_topup_threshold_display
			? formatMoneyForInput(wallet.auto_topup_threshold_display)
			: '';
		target = wallet.auto_topup_target_display
			? formatMoneyForInput(wallet.auto_topup_target_display)
			: '';
		sourceId = wallet.auto_topup_source_wallet_id ?? '';
		formError = '';
		void listWallets().then((rows) => {
			wallets = rows;
			if (!wallet.auto_topup_source_wallet_id) {
				sourceId = defaultAutoTopupSourceId(rows, wallet.id, wallet.currency);
			}
		});
	});

	async function save() {
		if (!wallet) return;
		const validation = validateAutoTopupForm(enabled, threshold, target, sourceId);
		if (validation === 'required') {
			formError = $_('wallets.autoTopup.error.required');
			return;
		}
		if (validation === 'range') {
			formError = $_('wallets.autoTopup.error.range');
			return;
		}
		if (validation === 'invalid') {
			formError = $_('wallets.autoTopup.error.invalid');
			return;
		}
		formError = '';
		saving = true;
		try {
			await updateWallet(wallet.id, {
				name: wallet.name,
				bank_id: wallet.bank_id ?? undefined,
				auto_topup_enabled: enabled,
				auto_topup_threshold: enabled ? toAPIAmount(threshold) : undefined,
				auto_topup_target: enabled ? toAPIAmount(target) : undefined,
				auto_topup_source_wallet_id: enabled ? sourceId : undefined
			});
			toast($_('wallets.autoTopup.saved'));
			onsaved();
			onclose();
		} catch (err) {
			toast.fromError(err);
		} finally {
			saving = false;
		}
	}
</script>

<ModalShell bind:open title={$_('wallets.autoTopup.title')} {onclose}>
	<div class="space-y-4">
		<label class="flex items-center justify-between gap-3">
			<span>{$_('wallets.autoTopup.enabled')}</span>
			<ToggleSwitch
				checked={enabled}
				label={$_('wallets.autoTopup.enabled')}
				onchange={() => (enabled = !enabled)}
			/>
		</label>
		{#if enabled}
			<div>
				<label class="mb-1 block text-sm" for="auto-topup-source">
					{$_('wallets.autoTopup.source')}
				</label>
				<Select
					id="auto-topup-source"
					bind:value={sourceId}
					options={sourceOptions}
					disabled={sourceOptions.length === 0}
				/>
			</div>
			<div>
				<label class="mb-1 block text-sm" for="auto-topup-threshold">
					{$_('wallets.autoTopup.threshold')}
				</label>
				<MoneyInput id="auto-topup-threshold" bind:value={threshold} />
			</div>
			<div>
				<label class="mb-1 block text-sm" for="auto-topup-target">
					{$_('wallets.autoTopup.target')}
				</label>
				<MoneyInput id="auto-topup-target" bind:value={target} />
			</div>
		{/if}
		{#if formError}
			<p class="text-sm text-red-600">{formError}</p>
		{/if}
	</div>

	{#snippet footer()}
		<button type="button" class="btn-ghost" disabled={saving} onclick={onclose}>
			{$_('common.cancel')}
		</button>
		<button type="button" class="btn-primary" disabled={saving} onclick={() => void save()}>
			{saving ? $_('common.loading') : $_('common.save')}
		</button>
	{/snippet}
</ModalShell>
