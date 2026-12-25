<script lang="ts">
	import { _ } from 'svelte-i18n';
	import type { CatalogScope } from '$lib/api/client';
	import { familyMe, familyNavLabelKey, inFamily } from '$lib/family/membership';

	let {
		value,
		onchange,
		mode = 'stats'
	}: {
		value: CatalogScope | 'personal' | 'family';
		onchange: (next: CatalogScope | 'personal' | 'family') => void;
		mode?: 'stats' | 'catalog';
	} = $props();

	const familyTabLabel = $derived(
		$familyMe.family
			? $_(familyNavLabelKey($familyMe))
			: $_('family.scope.family')
	);
	const tabs = $derived.by(() => {
		if (mode === 'catalog') {
			return [
				{ id: 'personal' as const, label: $_('family.scope.personal') },
				{ id: 'family' as const, label: familyTabLabel }
			];
		}
		return [
			{ id: 'all' as const, label: $_('family.scope.all') },
			{ id: 'personal' as const, label: $_('family.scope.personal') },
			{ id: 'family' as const, label: familyTabLabel }
		];
	});
</script>

{#if inFamily($familyMe)}
	<div class="flex flex-wrap items-center gap-2">
		{#each tabs as tab (tab.id)}
			<button
				type="button"
				class={tab.id === value ? 'tab tab-active' : 'tab'}
				onclick={() => onchange(tab.id)}
			>
				{tab.label}
			</button>
		{/each}
	</div>
{/if}
