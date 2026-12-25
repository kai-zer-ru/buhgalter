<script lang="ts">
	import WalletIcon from '$lib/components/WalletIcon.svelte';
	import CategoryIcon from '$lib/components/CategoryIcon.svelte';
	import { bankIconUrl } from '$lib/finance';
	import type { SelectOptionIcon } from '$lib/select-options';

	let { icon, size = 20 }: { icon: SelectOptionIcon; size?: number } = $props();
</script>

{#if icon.type === 'wallet'}
	<span class="shrink-0" aria-hidden="true">
		<WalletIcon type={icon.walletType} bankIcon={icon.bankIcon} {size} />
	</span>
{:else if icon.type === 'bank'}
	<img
		src={bankIconUrl(icon.iconPath)}
		alt=""
		class="shrink-0 rounded object-contain"
		width={size}
		height={size}
	/>
{:else}
	<span class="shrink-0" aria-hidden="true">
		<CategoryIcon icon={icon.icon} {size} />
	</span>
{/if}
