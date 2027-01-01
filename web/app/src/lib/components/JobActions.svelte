<script lang="ts">
	import { tick } from 'svelte';
	import { page } from '$app/state';
	import { applicationOf, type AppStatus, type Job } from '$lib/types';
	import { applyLabel } from '$lib/apply';
	import { deleteApplication, failure, saveApplication, signInHref } from '$lib/api';
	import { reveal } from '$lib/reveal';
	import NotesEditor from './NotesEditor.svelte';
	import StatusSelect from './StatusSelect.svelte';

	// Needs a {#key} per job: a slow answer must not show up on the next one.
	let { job }: { job: Job } = $props();

	// writable $derived: re-derives when the job changes, local assignments override
	let app = $derived(applicationOf(job));
	let error = $derived.by(() => {
		void app; // it was about the job as it was before
		return '';
	});
	let busy = $state(false);

	let barHeight = $state(0);
	let saveButton = $state<HTMLButtonElement>();
	let statusButton = $state<HTMLButtonElement>();
	let heading = $state<HTMLHeadingElement>();
	let fields = $state<HTMLDivElement>();

	const [verb, rest] = $derived(applyLabel(job.source));

	// app.css keeps the rest clear of the bar
	$effect(() => {
		const { style } = document.documentElement;
		style.setProperty('--bar', `${barHeight}px`);
		return () => style.removeProperty('--bar');
	});

	async function change(part: { status?: AppStatus; notes?: string }) {
		const answer = await saveApplication(job.id, part);
		// Only this part: saving notes must not change the status on the page, nor the other way round.
		app = app ? { ...app, ...part } : answer;
	}

	/** Runs work for a button that is gone afterwards, and then hands its focus to next. */
	async function run(work: () => Promise<void>, fallback: string, next: () => void) {
		if (busy) return;
		busy = true;
		error = '';
		const focused = document.activeElement;
		try {
			await work();
		} catch (e) {
			error = failure(e, fallback);
		}
		busy = false;
		await tick();
		// The visitor may have moved on meanwhile.
		if (!focused?.isConnected && document.activeElement === document.body) next();
	}

	const save = () =>
		run(
			() => change({}),
			'Failed to save',
			() => {
				statusButton?.focus(); // does nothing in the side column, where it is hidden
				// Not the field: arrow keys, pressed to read on, would change the status.
				if (document.activeElement === document.body) heading?.focus({ preventScroll: true });
			}
		);

	function remove() {
		if (busy || !confirm('Remove from my jobs? Your notes will be lost.')) return;
		run(
			async () => {
				await deleteApplication(job.id);
				app = undefined;
			},
			'Failed to remove',
			() => saveButton?.focus()
		);
	}

	function showStatus(e: MouseEvent) {
		if (e.detail > 1) return; // the second click of a double click on Save
		const select = fields?.querySelector('select');
		select?.scrollIntoView({ block: 'center' });
		select?.focus({ preventScroll: true });
	}

	const button = 'grow rounded-lg px-4 py-2.5 text-center text-sm font-medium lg:py-2';
	const primary = `${button} bg-blue-600 text-white hover:bg-blue-700`;
	const secondary = `${button} border border-gray-300 text-gray-700 hover:bg-gray-50 aria-disabled:opacity-50`;
</script>

{#snippet problem(place = '')}
	{#if error}<p {@attach reveal} role="alert" class="w-full text-xs text-red-600 {place}">
			{error}
		</p>{/if}
{/snippet}

<!-- From lg a side column, scrolling by itself if the window is too short for it. Below that the
	first part is a bar at the bottom, and the second a card in the page. -->
<div
	class="job-actions max-lg:contents lg:sticky lg:top-20 lg:col-start-2 lg:row-span-2 lg:row-start-1 lg:-m-1 lg:flex lg:max-h-[calc(100dvh-6rem)] lg:flex-col lg:gap-4 lg:self-start lg:overflow-y-auto lg:p-1"
>
	<div
		class="max-lg:px-page max-lg:fixed max-lg:inset-x-0 max-lg:bottom-0 max-lg:z-10 max-lg:border-t max-lg:border-gray-200 max-lg:bg-white max-lg:pb-[env(safe-area-inset-bottom)]"
	>
		<div bind:offsetHeight={barHeight} class="flex flex-wrap gap-3 max-lg:py-3 lg:flex-col">
			<a href={job.url} target="_blank" rel="noopener noreferrer" class={primary}>
				{verb} <span class="max-sm:sr-only">{rest}</span> ↗
			</a>
			{#if app}
				<button bind:this={statusButton} onclick={showStatus} class="{secondary} lg:hidden">
					Status: <span class="capitalize">{app.status}</span>
				</button>
			{:else if !page.data.user}
				<a href={signInHref(page.url)} data-sveltekit-reload class={secondary}>Sign in to save</a>
			{:else}
				<!-- not disabled while busy: that would drop the focus -->
				<button bind:this={saveButton} onclick={save} aria-disabled={busy} class={secondary}>
					Save to my jobs
				</button>
			{/if}
			<!-- above the buttons of the bar, so that they don't move -->
			{#if !app}{@render problem('max-lg:order-first')}{/if}
		</div>
	</div>

	{#if app}
		<div bind:this={fields} class="rounded-xl border border-gray-200 bg-white p-6 shadow-sm lg:p-4">
			<h2
				bind:this={heading}
				tabindex="-1"
				class="mb-4 text-sm font-semibold uppercase tracking-wide text-gray-400"
			>
				Application tracking
			</h2>
			<div class="flex flex-col gap-5">
				<StatusSelect application={app} save={change} />
				<NotesEditor application={app} save={change} />
				<div>
					<button
						onclick={remove}
						aria-disabled={busy}
						class="rounded-lg border border-gray-300 px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-50 aria-disabled:opacity-50"
					>
						Remove from my jobs
					</button>
				</div>
				{@render problem()}
			</div>
		</div>
	{/if}
</div>
