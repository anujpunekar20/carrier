<script lang="ts">
	import { page } from '$app/state';
	import type { Application, Job, Removed } from '$lib/types';
	import SaveToggle from './SaveToggle.svelte';
	import SourceLink from './SourceLink.svelte';
	import StatusBadge from './StatusBadge.svelte';

	let {
		job,
		application,
		removed,
		onchange
	}: {
		job: Job;
		application?: Application;
		removed?: Removed;
		onchange: (a?: Application, removed?: Removed) => void;
	} = $props();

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
	<!-- wraps when what is next to the title would leave it too little room -->
	<div class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
		<a href="/jobs/{job.id}" class="block min-w-0 flex-1 basis-32 scroll-my-20 wrap-anywhere">
			<h2 class="line-clamp-2 text-base font-semibold text-gray-900">{job.title}</h2>
			<p class="mt-0.5 text-sm text-gray-500">
				{job.company}{#if job.location}
					· {job.location}{/if}
			</p>
		</a>
		<div class="flex items-center gap-2">
			{#if application?.status === 'saved'}
				<!-- on phones the button says it, unless it is the sign-in link -->
				<span class="contents {page.data.user ? 'max-sm:hidden' : ''}">
					<StatusBadge status="saved" />
				</span>
			{/if}
			<SaveToggle {job} {application} {removed} {onchange} />
		</div>
	</div>

	<div class="mt-3 flex items-center gap-2 text-xs text-gray-400">
		<span class="rounded bg-gray-100 px-1.5 py-0.5 font-medium text-gray-600">
			<SourceLink {job} />
		</span>
		{#if job.posted_on}
			<span>{formatDate(job.posted_on)}</span>
		{/if}
	</div>
</div>
