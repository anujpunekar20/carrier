<script lang="ts">
	import type { Application } from '$lib/types';
	import { failure } from '$lib/api';
	import { reveal } from '$lib/reveal';

	let {
		application,
		save
	}: { application: Application; save: (part: { notes: string }) => Promise<void> } = $props();

	// svelte-ignore state_referenced_locally
	let notes = $state(application.notes ?? '');
	let message = $state('');
	let saving = $state(false);

	/** After Tab, Safari shows only the line with the cursor. The rest may be behind the bar. */
	function showWhole(e: KeyboardEvent & { currentTarget: Element }) {
		if (e.key === 'Tab') e.currentTarget.scrollIntoView({ block: 'nearest' });
	}

	async function handleSave() {
		if (saving) return;
		saving = true;
		message = '';
		try {
			await save({ notes });
			message = 'Saved';
		} catch (e) {
			message = failure(e, 'Failed to save');
		}
		saving = false;
		setTimeout(() => {
			if (message === 'Saved') message = ''; // an error stays until the next try
		}, 2000);
	}
</script>

<div class="flex flex-col gap-2">
	<label for="notes" class="text-sm font-medium text-gray-700">Notes</label>
	<textarea
		id="notes"
		bind:value={notes}
		rows={4}
		maxlength="5000"
		placeholder="Add notes about this application…"
		onkeyup={showWhole}
		class="rounded-lg border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none"
	></textarea>
	<div class="flex flex-wrap items-center gap-3">
		<span class="text-xs text-gray-400">{[...notes].length}/5000</span>
		<!-- not disabled while saving: that would drop the focus -->
		<button
			onclick={handleSave}
			aria-disabled={saving}
			class="rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700 aria-disabled:opacity-50"
		>
			{saving ? 'Saving…' : 'Save notes'}
		</button>
		{#if message}
			{@const failed = message !== 'Saved'}
			<span
				{@attach failed && reveal}
				role={failed ? 'alert' : undefined}
				class="text-xs text-gray-500">{message}</span
			>
		{/if}
	</div>
</div>
