<script lang="ts">
	import { page } from '$app/stores';
	import { getWallet, type Wallet } from '$lib/api/client';
	import { parseFormReturnPath } from '$lib/android/form-routes';
	import { leaveForm } from '$lib/android/form-nav';
	import WalletAutoTopupDialog from '$lib/components/WalletAutoTopupDialog.svelte';
	import PageLoadGate from '$lib/components/PageLoadGate.svelte';
	import { dataRefreshTick } from '$lib/offline/sync';
	import { reportPageLoadFailure } from '$lib/page-load';

	const walletId = $derived($page.params.id ?? '');
	const returnTo = $derived(
		parseFormReturnPath($page.url.searchParams.get('from'), `/wallets/${walletId}`)
	);

	let wallet = $state<Wallet | null>(null);
	let loading = $state(true);
	let loadError = $state<string | null>(null);

	$effect(() => {
		if (!walletId) return;
		void load();
	});

	async function load() {
		loading = true;
		try {
			wallet = await getWallet(walletId);
			loadError = null;
		} catch (err) {
			const msg = reportPageLoadFailure(err, { hasData: !!wallet });
			if (msg) loadError = msg;
		} finally {
			loading = false;
		}
	}

	function finish() {
		dataRefreshTick.update((n) => n + 1);
		void leaveForm(returnTo);
	}
</script>

<PageLoadGate {loading} error={loadError} onretry={() => void load()} inline>
	{#if wallet}
		<WalletAutoTopupDialog
			variant="page"
			{wallet}
			backHref={returnTo}
			onclose={finish}
			onsaved={finish}
		/>
	{/if}
</PageLoadGate>
