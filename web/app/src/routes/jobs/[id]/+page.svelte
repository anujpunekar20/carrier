<script lang="ts">
	import JobHeader from '$lib/components/JobHeader.svelte';
	import JobMeta from '$lib/components/JobMeta.svelte';
	import StatusSelect from '$lib/components/StatusSelect.svelte';
	import NotesEditor from '$lib/components/NotesEditor.svelte';
	import DeleteButton from '$lib/components/DeleteButton.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
</script>

<div class="flex flex-col gap-8">
	<a href="/" class="text-sm text-gray-500 hover:text-gray-700">← Back to jobs</a>

	<div class="rounded-xl border border-gray-200 bg-white p-6 shadow-sm">
		<JobHeader job={data.job} />

		<hr class="my-5 border-gray-100" />

		<JobMeta job={data.job} />

		{#if data.job.description}
			<div class="mt-5">
				<h2 class="mb-2 text-sm font-medium text-gray-700">Description</h2>
				{#if data.job.description_html}
					<div class="job-description text-sm text-gray-600">
						<!-- eslint-disable-next-line svelte/no-at-html-tags -- sanitized by the scraper (bluemonday UGC policy); the API never accepts client HTML -->
						{@html data.job.description_html}
					</div>
				{:else}
					<p class="whitespace-pre-wrap text-sm text-gray-600">{data.job.description}</p>
				{/if}
			</div>
		{/if}
	</div>

	<div class="rounded-xl border border-gray-200 bg-white p-6 shadow-sm">
		<h2 class="mb-4 text-sm font-semibold uppercase tracking-wide text-gray-400">
			Application tracking
		</h2>
		<div class="flex flex-col gap-5">
			<StatusSelect job={data.job} />
			<NotesEditor job={data.job} />
		</div>
	</div>

	<div class="flex justify-end">
		<DeleteButton id={data.job.id} />
	</div>
</div>
