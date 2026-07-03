<script lang="ts">
	import type { Job } from '$lib/types';
	import { updateJob } from '$lib/api';

	let { job }: { job: Job } = $props();

	let notes = $state(job.notes ?? '');
	let message = $state('');
	let saving = $state(false);

	async function handleSave() {
		saving = true;
		try {
			await updateJob(job.id, { notes });
			message = 'Saved';
		} catch {
			message = 'Failed to save';
		}
		saving = false;
		setTimeout(() => (message = ''), 2000);
	}
</script>

<div class="flex flex-col gap-2">
	<label for="notes" class="text-sm font-medium text-gray-700">Notes</label>
	<textarea
		id="notes"
		bind:value={notes}
		rows={4}
		placeholder="Add notes about this application…"
		class="rounded-lg border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none"
	></textarea>
	<div class="flex items-center gap-3">
		<button
			onclick={handleSave}
			disabled={saving}
			class="rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
		>
			{saving ? 'Saving…' : 'Save notes'}
		</button>
		{#if message}
			<span class="text-xs text-gray-500">{message}</span>
		{/if}
	</div>
</div>
