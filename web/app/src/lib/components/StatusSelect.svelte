<script lang="ts">
	import type { AppStatus, Application } from '$lib/types';
	import { failure, saveApplication } from '$lib/api';

	let {
		jobId,
		application,
		onchange
	}: { jobId: number; application: Application; onchange: (a: Application) => void } = $props();

	// svelte-ignore state_referenced_locally
	let status = $state<AppStatus>(application.status);
	let message = $state('');

	async function handleChange() {
		message = '';
		try {
			onchange(await saveApplication(jobId, { status }));
			message = 'Saved';
		} catch (e) {
			status = application.status;
			message = failure(e, 'Failed to save');
		}
		setTimeout(() => {
			if (message === 'Saved') message = ''; // an error stays until the next try
		}, 2000);
	}
</script>

<div class="flex items-center gap-3">
	<label for="status" class="text-sm font-medium text-gray-700">Status</label>
	<select
		id="status"
		bind:value={status}
		onchange={handleChange}
		class="rounded-lg border border-gray-300 px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none"
	>
		<option value="saved">Saved</option>
		<option value="applied">Applied</option>
		<option value="interview">Interview</option>
		<option value="offer">Offer</option>
		<option value="rejected">Rejected</option>
	</select>
	{#if message}
		<span class="text-xs text-gray-500">{message}</span>
	{/if}
</div>
