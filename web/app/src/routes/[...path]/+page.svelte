<script lang="ts">
	import Problem from '$lib/components/Problem.svelte';
</script>

<!-- Any other address. Without this page SvelteKit shows its own 404, and only once the host
answers another request. -->
<Problem problem={{ message: "This page doesn't exist." }} retry={null} />
