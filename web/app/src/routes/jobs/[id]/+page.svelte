<script lang="ts">
	import JobActions from '$lib/components/JobActions.svelte';
	import JobHeader from '$lib/components/JobHeader.svelte';
	import JobMeta from '$lib/components/JobMeta.svelte';
	import type { Job } from '$lib/types';
	import type { PageData } from './$types';

	// without a job, the layout shows data.problem instead of this page
	let { data }: { data: PageData & { job: Job } } = $props();

	// data is new after every load, even one of another part of the page; the job may not be
	let job = $derived(data.job);
</script>

{#key job.id}
	<div class="flex flex-col gap-8 pb-(--bottom)">
		<a href="/" class="text-sm text-gray-500 hover:text-gray-700">← Back to jobs</a>

		<!-- 1fr: the space that a tall side column needs goes below the header, not into it -->
		<div class="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_18rem] lg:grid-rows-[auto_1fr]">
			<div class="rounded-xl border border-gray-200 bg-white p-6 shadow-sm">
				<JobHeader {job} />

				<hr class="my-5 border-gray-100" />

				<JobMeta {job} />
			</div>

			<!-- before the description, so that the keyboard gets here before all the links in it -->
			<JobActions {job} />

			{#if job.description}
				<div class="self-start rounded-xl border border-gray-200 bg-white p-6 shadow-sm">
					<h2 class="mb-2 text-sm font-medium text-gray-700">Description</h2>
					{#if job.description_html}
						<div class="job-description text-sm text-gray-600">
							<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized by the scraper (bluemonday UGC policy); the API never accepts client HTML -->
							{@html job.description_html}
						</div>
					{:else}
						<p class="whitespace-pre-wrap text-sm text-gray-600 wrap-anywhere">{job.description}</p>
					{/if}
				</div>
			{/if}
		</div>
	</div>
{/key}
