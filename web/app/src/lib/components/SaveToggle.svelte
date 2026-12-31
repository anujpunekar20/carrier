<script lang="ts">
	import type { Application, Job } from '$lib/types';
	import { saveApplication, deleteApplication, failure, signInHref } from '$lib/api';
	import { page } from '$app/state';

	let {
		job,
		application,
		onchange
	}: { job: Job; application?: Application; onchange: (a?: Application) => void } = $props();

	let busy = $state(false);
	let error = $state('');

	async function toggle() {
		if (application?.notes && !confirm('Remove from my jobs? Your notes will be lost.')) return;
		busy = true;
		error = '';
		try {
			if (application) {
				await deleteApplication(job.id);
				onchange(undefined);
			} else {
				onchange(await saveApplication(job.id, {}));
			}
		} catch (e) {
			error = failure(e, 'Failed');
		}
		busy = false;
	}
</script>

{#if !page.data.user}
	<a
		href={signInHref(page.url)}
		data-sveltekit-reload
		class="rounded-lg border border-gray-300 px-3 py-1 text-xs font-medium text-gray-700 hover:bg-gray-50"
	>
		Sign in to save
	</a>
{:else}
	<button
		onclick={toggle}
		disabled={busy}
		class="rounded-lg border px-3 py-1 text-xs font-medium disabled:opacity-50 {application
			? 'border-green-300 bg-green-50 text-green-700 hover:bg-green-100'
			: 'border-gray-300 text-gray-700 hover:bg-gray-50'}"
	>
		{application ? 'Saved ✓' : 'Save'}
	</button>
{/if}
{#if error}
	<span class="text-xs text-red-600">{error}</span>
{/if}
