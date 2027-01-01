<script lang="ts">
	import { afterNavigate } from '$app/navigation';

	let { value = '', onsubmit }: { value?: string; onsubmit: (q: string) => void } = $props();

	const fromUrl = () => value;

	let input = $state(fromUrl());

	// Links and Back/Forward reset the box to the URL; changing a filter (goto) keeps
	// text that was typed but not submitted.
	afterNavigate(({ type }) => {
		if (type === 'link' || type === 'popstate') input = fromUrl();
	});

	function handleSubmit(e: Event) {
		e.preventDefault();
		onsubmit(input);
	}
</script>

<form onsubmit={handleSubmit} class="flex gap-2">
	<input
		type="search"
		bind:value={input}
		placeholder="Search title, skill or company"
		class="w-full rounded-lg border border-gray-300 px-4 py-2 text-sm focus:border-blue-500 focus:outline-none"
	/>
	<button
		type="submit"
		class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700"
	>
		Search
	</button>
</form>
