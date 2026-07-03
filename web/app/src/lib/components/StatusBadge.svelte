<script lang="ts">
	import type { Job } from '$lib/types';

	let { status }: { status?: Job['status'] } = $props();

	const styles: Record<NonNullable<Job['status']>, string> = {
		saved: 'bg-gray-100 text-gray-600',
		applied: 'bg-blue-100 text-blue-700',
		interview: 'bg-yellow-100 text-yellow-700',
		offer: 'bg-green-100 text-green-700',
		rejected: 'bg-red-100 text-red-600'
	};
</script>

{#if status}
	<span
		class="inline-block rounded-full px-2 py-0.5 text-xs font-medium capitalize {styles[status]}"
	>
		{status}
	</span>
{/if}
