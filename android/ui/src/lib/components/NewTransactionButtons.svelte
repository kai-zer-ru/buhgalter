<script lang="ts">
	import { _ } from 'svelte-i18n';
	import IconButton from '$lib/components/IconButton.svelte';

	let {
		onincome,
		onexpense,
		onreceipt,
		ontransfer
	}: {
		onincome?: () => void;
		onexpense?: () => void;
		onreceipt?: () => void;
		ontransfer?: () => void;
	} = $props();
</script>

{#if onincome}
	<IconButton
		icon="income"
		label={$_('transactions.type.income')}
		variant="primary"
		onclick={onincome}
	/>
{/if}
{#if onexpense}
	<IconButton icon="expense" label={$_('transactions.type.expense')} onclick={onexpense} />
{/if}
{#if onreceipt}
	<IconButton icon="receipt" label={$_('receipt.title')} onclick={onreceipt} />
{/if}
{#if ontransfer}
	<IconButton icon="transfer" label={$_('transactions.transfer')} onclick={ontransfer} />
{/if}
