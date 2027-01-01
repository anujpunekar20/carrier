<script lang="ts">
	import { applicationOf, type Job } from '$lib/types';
	import SaveToggle from './SaveToggle.svelte';
	import StatusBadge from './StatusBadge.svelte';

	let { job }: { job: Job } = $props();

	// svelte-ignore state_referenced_locally
	let app = $state(applicationOf(job));

	function formatDate(s?: string) {
		if (!s) return null;
		return new Date(s).toLocaleDateString('en-US', {
			month: 'short',
			day: 'numeric',
			year: 'numeric'
		});
	}
</script>

<div
	class="rounded-xl border border-gray-200 bg-white p-5 shadow-sm transition hover:border-blue-300 hover:shadow-md"
>
	<!-- wraps when a long error next to the button would push the title out -->
	<div class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
		<a href="/jobs/{job.id}" class="block min-w-0 flex-1 basis-24">
			<h2 class="truncate text-base font-semibold text-gray-900">{job.title}</h2>
			<p class="mt-0.5 text-sm text-gray-500">
				{job.company}{#if job.location}
					· {job.location}{/if}
			</p>
		</a>
		<div class="flex items-center gap-2">
			{#if app}
				<StatusBadge status={app.status} />
			{/if}
			<SaveToggle {job} application={app} onchange={(a) => (app = a)} />
		</div>
	</div>

	<div class="mt-3 flex items-center gap-2 text-xs text-gray-400">
		<span class="rounded bg-gray-100 px-1.5 py-0.5 font-medium text-gray-600">{job.source}</span>
		{#if job.posted_on}
			<span>{formatDate(job.posted_on)}</span>
		{/if}
	</div>
</div>
