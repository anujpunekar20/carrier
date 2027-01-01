<script lang="ts">
	import { expoOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { fade, fly } from 'svelte/transition';
	import { failure, saveApplication, type RequestError } from '$lib/api';
	import type { Application, Removed } from '$lib/types';

	// One bar for all, so that it stays small on a phone. Every removal starts the time again.
	let {
		removed,
		onundone,
		onclose
	}: {
		removed: Removed[];
		onundone: (restored: Application[], failed: Removed[], start: number) => void;
		onclose: () => void;
	} = $props();

	let hover = $state(false);
	let focus = $state(false);
	let busy = $state(false);

	const undoable = $derived(removed.filter((a) => !a.gone));
	const problems = $derived(removed.flatMap((a) => a.problem ?? []));
	const lines = $derived.by(() => {
		const sure = undoable.length - problems.length;
		const gone = removed.length - undoable.length;
		const all = [...new Set(problems)];
		if (sure) all.unshift(sure > 1 ? `Removed ${sure} jobs` : 'Removed from your jobs');
		if (gone === 1) all.push("One job is no longer on Carrier, so it can't come back.");
		if (gone > 1) all.push(`${gone} jobs are no longer on Carrier, so they can't come back.`);
		return all;
	});

	// With a problem it stays, because it is the only way back.
	$effect(() => {
		if (!removed.length || hover || focus || busy || problems.length) return;
		const timer = setTimeout(onclose, 8_000);
		return () => clearTimeout(timer);
	});

	async function undo() {
		if (busy) return;
		busy = true;
		const start = performance.now();
		const restored: Application[] = [];
		const failed: Removed[] = [];
		await Promise.all(
			undoable.map(async (a) => {
				try {
					// No status: only saved jobs can be removed here, and another tab may have changed it since.
					restored.push(await saveApplication(a.job_id, { notes: a.notes }));
				} catch (e) {
					const gone = (e as RequestError).status === 404;
					const problem = gone ? undefined : failure(e, "Couldn't undo. Please try again.");
					failed.push({ ...a, gone, problem });
				}
			})
		);
		onundone(restored, failed, start);
		busy = false;
	}

	const button =
		'shrink-0 rounded px-2 py-2 font-semibold text-blue-300 hover:text-white aria-disabled:opacity-50';
</script>

<div
	role="group"
	aria-label="Removed jobs"
	onpointerenter={() => (hover = true)}
	onpointerleave={() => (hover = false)}
	onfocusin={() => (focus = true)}
	onfocusout={() => (focus = false)}
	in:fly={{ y: prefersReducedMotion.current ? 0 : 8, duration: 180, easing: expoOut }}
	out:fade={{ duration: 120 }}
	class="pointer-events-auto mx-auto flex w-fit items-center gap-1 rounded-lg bg-gray-900 py-1 pr-2 pl-4 text-sm text-white shadow-lg"
>
	<p class="mr-2 py-2">
		<!-- new after every try, so that the same text is announced again -->
		{#key removed}
			{#each lines as line (line)}<span class="block">{line}</span>{/each}
		{/key}
	</p>
	{#if undoable.length}
		<button onclick={undo} aria-disabled={busy} class={button}>Undo</button>
	{/if}
	{#if problems.length}
		<button onclick={onclose} class={button}>Close</button>
	{/if}
</div>
