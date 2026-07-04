<script lang="ts">
	import '../app.css';

	let { children } = $props();
</script>

<div class="min-h-screen bg-gray-50">
	<header class="fixed top-0 right-0 left-0 z-10 border-b border-gray-200 bg-white px-6 py-4">
		<a href="/" class="text-xl font-semibold tracking-tight text-gray-900">Carrier</a>
	</header>
	<main class="mx-auto max-w-5xl px-6 py-8 pt-20">
		{@render children()}
	</main>
</div>
