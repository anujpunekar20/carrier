<script lang="ts">
	import JobHeader from '$lib/components/JobHeader.svelte';
	import JobMeta from '$lib/components/JobMeta.svelte';
	import StatusSelect from '$lib/components/StatusSelect.svelte';
	import NotesEditor from '$lib/components/NotesEditor.svelte';
	import { applicationOf, type Job } from '$lib/types';
	import { saveApplication, deleteApplication, failure, signInHref } from '$lib/api';
	import { page } from '$app/state';
	import type { PageData } from './$types';

	// without a job, the layout shows data.problem instead of this page
	let { data }: { data: PageData & { job: Job } } = $props();

	// data is new after every load, even one of another part of the page; the job may not be
	let job = $derived(data.job);
	// writable $derived: re-derives when the job changes, local assignments override
	let app = $derived(applicationOf(job));
	let error = $state('');
	let busy = $state(false);

	async function save() {
		busy = true;
		error = '';
		try {
			app = await saveApplication(data.job.id, {});
		} catch (e) {
			error = failure(e, 'Failed to save');
		}
		busy = false;
	}

	async function remove() {
		if (!confirm('Remove from my jobs? Your notes will be lost.')) return;
		busy = true;
		error = '';
		try {
			await deleteApplication(data.job.id);
			app = undefined;
		} catch (e) {
			error = failure(e, 'Failed to remove');
		}
		busy = false;
	}
</script>

{#key data.job.id}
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
				{#if app}
					<StatusSelect jobId={data.job.id} application={app} onchange={(a) => (app = a)} />
					<NotesEditor jobId={data.job.id} application={app} onchange={(a) => (app = a)} />
					<div>
						<button
							onclick={remove}
							disabled={busy}
							class="rounded-lg border border-gray-300 px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-50 disabled:opacity-50"
						>
							Remove from my jobs
						</button>
					</div>
				{:else if !page.data.user}
					<div>
						<a
							href={signInHref(page.url)}
							data-sveltekit-reload
							class="inline-block rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700"
						>
							Sign in to save
						</a>
					</div>
				{:else}
					<div>
						<button
							onclick={save}
							disabled={busy}
							class="rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
						>
							Save to my jobs
						</button>
					</div>
				{/if}
				{#if error}
					<p class="text-xs text-red-600">{error}</p>
				{/if}
			</div>
		</div>
	</div>
{/key}
