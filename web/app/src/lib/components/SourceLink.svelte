<script lang="ts">
	import { sourceName } from '$lib/apply';
	import type { Job } from '$lib/types';

	// Most sources let us show their jobs only with their name and a link to their listing.
	let { job }: { job: Job } = $props();
</script>

<a href={job.url} target="_blank" rel="noopener noreferrer" class="underline hover:text-gray-900">
	<span class="sr-only">Original listing of {job.title}:</span>
	{sourceName(job.source)} <span aria-hidden="true">↗</span>
</a>
