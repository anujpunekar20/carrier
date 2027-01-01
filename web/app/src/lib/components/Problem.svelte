<script lang="ts">
	import { beforeNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import type { Problem } from '$lib/problem';
	import { reload } from '$lib/reload';

	let {
		problem,
		retry = reload,
		browse = true
	}: { problem: Problem; retry?: (() => Promise<void>) | null; browse?: boolean } = $props();

	let busy = $state(false);

	async function tryAgain() {
		if (busy || !retry) return;
		busy = true;
		await retry();
		busy = false;
	}

	// Searching for the same words again, or clicking the logo, may lead to the address that
	// failed. SvelteKit loads nothing for the address it is on.
	beforeNavigate(({ to, type, cancel }) => {
		if (!retry || type === 'popstate' || to?.url.href !== page.url.href) return;
		cancel();
		tryAgain();
	});
</script>

<div class="flex flex-col items-center gap-5 py-16 text-center">
	<!-- key: the same message is announced again. The button stays, and keeps the focus. -->
	<div role="alert">
		{#key problem}
			<h1 class="text-lg font-medium text-gray-900">{problem.message}</h1>
		{/key}
	</div>
	<div class="flex flex-wrap justify-center gap-3">
		{#if retry}
			<button
				onclick={tryAgain}
				aria-disabled={busy}
				class="rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700 aria-disabled:opacity-50"
			>
				Try again
			</button>
		{/if}
		{#if browse}
			<a
				href="/"
				class="rounded-lg border border-gray-300 px-4 py-1.5 text-sm font-medium text-gray-700 hover:bg-gray-50"
			>
				Browse jobs
			</a>
		{/if}
	</div>
</div>
