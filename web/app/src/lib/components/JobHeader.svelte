<script lang="ts">
	import type { Job } from '$lib/types';

	let { job }: { job: Job } = $props();
</script>

<div>
	<h1 class="text-2xl font-bold text-gray-900">{job.title}</h1>
	<p class="mt-1 text-lg text-gray-600">{job.company}</p>

	<div class="mt-2 flex flex-wrap gap-3 text-sm text-gray-500">
		{#if job.location}<span>{job.location}</span>{/if}
		{#if job.employment_type}<span class="capitalize">{job.employment_type}</span>{/if}
		{#if job.salary}<span>{job.salary}</span>{/if}
	</div>

	<a
		href={job.url}
		target="_blank"
		rel="noopener noreferrer"
		class="mt-3 inline-block text-sm font-medium text-blue-600 hover:underline"
	>
		View original posting ↗
	</a>
</div>
