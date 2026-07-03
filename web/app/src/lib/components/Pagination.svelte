<script lang="ts">
	let {
		page,
		total,
		limit,
		onpage
	}: {
		page: number;
		total: number;
		limit: number;
		onpage: (p: number) => void;
	} = $props();

	let totalPages = $derived(Math.max(1, Math.ceil(total / limit)));
</script>

<div class="flex items-center justify-between text-sm text-gray-600">
	<button
		onclick={() => onpage(page - 1)}
		disabled={page <= 1}
		class="rounded-lg border border-gray-300 px-3 py-1.5 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-40"
	>
		← Prev
	</button>

	<span>Page {page} of {totalPages} <span class="text-gray-400">({total} jobs)</span></span>

	<button
		onclick={() => onpage(page + 1)}
		disabled={page >= totalPages}
		class="rounded-lg border border-gray-300 px-3 py-1.5 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-40"
	>
		Next →
	</button>
</div>
