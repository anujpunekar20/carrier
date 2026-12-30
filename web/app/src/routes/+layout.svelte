<script lang="ts">
	import '../app.css';

	import { page } from '$app/state';
	import { invalidateAll } from '$app/navigation';
	import { logout, signInHref } from '$lib/api';

	let { children, data } = $props();

	async function signOut() {
		try {
			await logout();
		} catch {
			// fall through: refresh auth state regardless
		}
		await invalidateAll();
	}
</script>

<div class="min-h-screen bg-gray-50">
	<header
		class="fixed top-0 right-0 left-0 z-10 flex items-center justify-between gap-3 border-b border-gray-200 bg-white px-6 py-4"
	>
		<a href="/" class="text-xl font-semibold tracking-tight text-gray-900">Carrier</a>
		{#if data.user}
			<div class="flex min-w-0 items-center gap-3 text-sm text-gray-700">
				<a href="/resume" class="font-medium hover:text-gray-900 hover:underline">Resume</a>
				<span class="truncate">{data.user.name || data.user.email}</span>
				<button
					onclick={signOut}
					class="shrink-0 rounded-lg border border-gray-300 px-3 py-1 text-xs font-medium hover:bg-gray-50"
				>
					Sign out
				</button>
			</div>
		{:else}
			<a
				href={signInHref(page.url)}
				data-sveltekit-reload
				class="rounded-lg border border-gray-300 px-3 py-1 text-sm font-medium text-gray-700 hover:bg-gray-50"
			>
				Sign in with Google
			</a>
		{/if}
	</header>
	<main class="mx-auto max-w-5xl px-6 py-8 pt-20">
		{@render children()}
	</main>
</div>
