<script lang="ts">
	import Problem from '$lib/components/Problem.svelte';
	import { failure, wake, WRONG } from '$lib/api';
	import { track } from '$lib/reload';

	// Failed requests don't come here: see lib/problem.ts. This is for a page whose code is broken or
	// didn't load, which only a reload can fix.
	let problem = $state.raw({ message: WRONG });

	async function retry() {
		try {
			await track(wake());
			location.reload();
		} catch (e) {
			if ((e as Error).name !== 'AbortError') problem = { message: failure(e, WRONG) };
		}
	}
</script>

<Problem {problem} {retry} />
