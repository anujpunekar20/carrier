<script lang="ts">
	import type { Job } from '$lib/types';
	import SourceLink from './SourceLink.svelte';

	let { job }: { job: Job } = $props();

	function formatDate(s?: string) {
		if (!s) return null;
		return new Date(s).toLocaleDateString('en-US', {
			month: 'short',
			day: 'numeric',
			year: 'numeric'
		});
	}
</script>

<dl class="flex flex-wrap gap-x-6 gap-y-2 text-sm text-gray-500">
	<div>
		<dt class="inline font-medium text-gray-700">Source:</dt>
		<dd class="inline"><SourceLink {job} /></dd>
	</div>
	{#if job.posted_on}
		<div>
			<dt class="inline font-medium text-gray-700">Posted:</dt>
			<dd class="inline">{formatDate(job.posted_on)}</dd>
		</div>
	{/if}
	<div>
		<dt class="inline font-medium text-gray-700">Scraped:</dt>
		<dd class="inline">{formatDate(job.scraped_at)}</dd>
	</div>
</dl>
