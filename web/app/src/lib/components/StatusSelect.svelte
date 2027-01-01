<script lang="ts">
	import type { AppStatus, Application } from '$lib/types';
	import { failure } from '$lib/api';
	import { reveal } from '$lib/reveal';

	let {
		application,
		save
	}: { application: Application; save: (part: { status: AppStatus }) => Promise<void> } = $props();

	let chosen = $state<AppStatus>(); // until the last change has its answer
	let message = $state('');
	let changes = 0;

	async function handleChange(e: Event & { currentTarget: HTMLSelectElement }) {
		const change = ++changes;
		const status = (chosen = e.currentTarget.value as AppStatus);
		message = '';
		let result = 'Saved';
		try {
			await save({ status });
		} catch (e) {
			result = failure(e, 'Failed to save');
		}
		if (change !== changes) return; // the visitor has chosen again
		chosen = undefined;
		message = result;
		setTimeout(() => {
			if (message === 'Saved') message = ''; // an error stays until the next try
		}, 2000);
	}
</script>

<div class="flex flex-wrap items-center gap-3">
	<label for="status" class="text-sm font-medium text-gray-700">Status</label>
	<select
		id="status"
		value={chosen ?? application.status}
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
		{@const failed = message !== 'Saved'}
		<span
			{@attach failed && reveal}
			role={failed ? 'alert' : undefined}
			class="text-xs text-gray-500">{message}</span
		>
	{/if}
</div>
