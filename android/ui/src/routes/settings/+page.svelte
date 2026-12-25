<script lang="ts">
	import SectionNavHub from '$lib/components/SectionNavHub.svelte';
	import { androidSettingsNavItems } from '$lib/android/nav-items';
	import { featureFlags } from '$lib/features';
	import { familyMe, familyNavLabelKey } from '$lib/family/membership';

	const items = $derived.by(() => {
		void $featureFlags;
		return androidSettingsNavItems({ familyLabelKey: familyNavLabelKey($familyMe) });
	});
</script>

<SectionNavHub {items} />
