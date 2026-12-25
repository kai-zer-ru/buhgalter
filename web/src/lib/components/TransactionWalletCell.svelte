<script lang="ts">
	import EntityLink from '$lib/components/EntityLink.svelte';
	import type { Transaction } from '$lib/api/client';
	import { _ } from 'svelte-i18n';
	import {
		transferWalletIds,
		transferRoute,
		type WalletLabelMode
	} from '$lib/transaction-display';

	let {
		tx,
		siblings = [],
		mode = 'plain'
	}: {
		tx: Transaction;
		siblings?: Transaction[];
		mode?: WalletLabelMode;
	} = $props();

	type WalletRef = { id: string; name: string; status?: string; masked?: boolean };

	function statusForWalletId(walletId: string): string | undefined {
		if (walletId === tx.wallet_id) return tx.wallet_status;
		if (walletId === tx.transfer_wallet_id) return tx.transfer_wallet_status;
		return undefined;
	}

	const route = $derived.by(() => {
		if (tx.type !== 'transfer') {
			const name = tx.wallet_name ?? '';
			if (!name) return { prefix: '', wallets: [] as WalletRef[] };
			const label = mode === 'plain' ? name : tx.type === 'expense' ? `с ${name}` : `на ${name}`;
			return {
				prefix: mode === 'plain' ? '' : label.slice(0, label.indexOf(name)),
				wallets: [{ id: tx.wallet_id, name, status: tx.wallet_status }]
			};
		}

		const names = transferRoute(tx, siblings);
		const { fromWalletId, toWalletId } = transferWalletIds(tx, siblings);
		const maskTo = Boolean(tx.transfer_wallet_masked && tx.transfer_is_out);
		const maskFrom = Boolean(tx.transfer_wallet_masked && !tx.transfer_is_out);
		const wallets: WalletRef[] = [];
		if (names.from && (fromWalletId || maskFrom)) {
			wallets.push({
				id: fromWalletId,
				name: names.from,
				status: statusForWalletId(fromWalletId),
				masked: maskFrom
			});
		}
		if (names.to && (toWalletId || maskTo)) {
			wallets.push({
				id: toWalletId,
				name: names.to,
				status: statusForWalletId(toWalletId),
				masked: maskTo
			});
		}
		return { prefix: '', wallets };
	});
</script>

{#snippet walletLink(ref: WalletRef)}
	{#if ref.masked || !ref.id}
		<span>{ref.name}</span>
	{:else}
		<EntityLink kind="wallet" id={ref.id} label={ref.name} />
	{/if}
	{#if ref.status === 'archived'}
		<span class="text-xs" style:color="var(--text-muted)"> ({$_('wallets.status.archived')})</span>
	{:else if ref.status === 'deleted'}
		<span class="text-xs" style:color="var(--text-muted)"> ({$_('wallets.status.deleted')})</span>
	{/if}
{/snippet}

{#if route.wallets.length === 0}
	<span>—</span>
{:else if route.wallets.length === 1}
	{#if route.prefix}
		<span>{route.prefix}</span>
	{/if}
	{@render walletLink(route.wallets[0])}
{:else}
	{@render walletLink(route.wallets[0])}
	<span> → </span>
	{@render walletLink(route.wallets[1])}
{/if}
