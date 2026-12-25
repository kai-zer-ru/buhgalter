<script lang="ts">
	import { _ } from 'svelte-i18n';
	import BackLink from '$lib/components/BackLink.svelte';
	import ShopsTab from '$lib/settings/ShopsTab.svelte';
</script>

<svelte:head>
	<title>{$_('nav.shops')} — {$_('app.title')}</title>
</svelte:head>

<div class="space-y-6">
	<BackLink
		items={[
			{ href: '/', label: $_('nav.home') },
			{ href: '/shops', label: $_('nav.shops') }
		]}
	/>
	<h1 class="text-2xl font-semibold">{$_('nav.shops')}</h1>
	<ShopsTab />
</div>
