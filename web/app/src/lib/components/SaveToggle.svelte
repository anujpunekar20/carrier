<script lang="ts">
	import { tick } from 'svelte';
	import type { Application, Job, Removed } from '$lib/types';
	import {
		saveApplication,
		deleteApplication,
		failure,
		signInHref,
		type RequestError
	} from '$lib/api';
	import { page } from '$app/state';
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

	let busy = $state(false);
	let error = $derived.by(() => {
		void application; // it was about the job as it was before
		return '';
	});
	let button = $state<HTMLButtonElement>();
	let link = $state<HTMLAnchorElement>();

	/** Without Carrier's answer nobody knows if it worked, so undo has to be offered too. */
	async function remove() {
		try {
			await deleteApplication(job.id);
		} catch (e) {
			if ((e as RequestError).status) throw e;
			return 'No answer from Carrier. The removal may not have worked.';
		}
	}

	async function toggle() {
		if (busy) return;
		busy = true;
		error = '';
		const before = application;
		const focused = document.activeElement === button;
		try {
			// Without notes this changes nothing. It returns what the job is now, because another tab
			// may have moved it past "Saved" since this list was loaded.
			const now = await saveApplication(job.id, { notes: removed?.notes });
			if (before && now.status === 'saved') {
				const problem = await remove();
				// It has no notes if another tab had removed it already.
				onchange(undefined, { ...now, notes: now.notes || before.notes, problem });
			} else {
				onchange(now);
			}
		} catch (e) {
			error = failure(e, 'Failed');
		}
		busy = false;
		await tick();
		// The button may be a link now. The visitor may also have moved on meanwhile.
		if (focused && document.activeElement === document.body) link?.focus();
	}
</script>

{#if application && application.status !== 'saved'}
	<a bind:this={link} href="/jobs/{job.id}" class="py-1">
		<span class="sr-only">Status:</span>
		<StatusBadge status={application.status} />
	</a>
{:else if !page.data.user}
	<a
		href={signInHref(page.url)}
		data-sveltekit-reload
		class="rounded-lg border border-gray-300 px-3 py-1 text-xs font-medium text-gray-700 hover:bg-gray-50"
	>
		Sign in to save
	</a>
{:else}
	<!-- not disabled while busy: that would drop the focus -->
	<button
		bind:this={button}
		onclick={toggle}
		aria-disabled={busy}
		class="rounded-lg border px-3 py-1 text-xs font-medium aria-disabled:opacity-50 {application
			? 'border-green-300 bg-green-50 text-green-700 hover:bg-green-100'
			: 'border-gray-300 text-gray-700 hover:bg-gray-50'}"
	>
		{application ? 'Saved ✓' : 'Save'}
	</button>
{/if}
{#if error}
	<span class="text-xs text-red-600">{error}</span>
{/if}
