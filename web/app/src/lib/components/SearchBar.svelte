<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import { navigating } from '$app/state';

	let { value = '', onsubmit }: { value?: string; onsubmit: (q: string) => void } = $props();

	const fromUrl = () => value;

	let input = $state(fromUrl());

	// Links and Back/Forward reset the box to the URL; changing a filter (goto) keeps
	// text that was typed but not submitted. Kept until a list has loaded, because a goto can
	// overtake a link: a retry, or a filter chosen meanwhile.
	let follow = false;
	$effect(() => {
		const { to, type } = navigating;
		if (to?.url.pathname === '/' && type !== 'goto') follow = true;
	});
	afterNavigate(() => {
		if (follow) input = fromUrl();
		follow = false;
	});

	function handleSubmit(e: Event) {
		e.preventDefault();
		follow = false;
		onsubmit(input);
	}
</script>

<form onsubmit={handleSubmit} class="flex gap-2">
	<input
		type="search"
		bind:value={input}
		oninput={() => (follow = false)}
		maxlength="200"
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
