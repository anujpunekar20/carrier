<script lang="ts">
	import { deleteJob } from '$lib/api';
	import { goto } from '$app/navigation';

	let { id }: { id: number } = $props();

	let deleting = $state(false);

	async function handleDelete() {
		if (!confirm('Delete this job? This cannot be undone.')) return;
		deleting = true;
		try {
			await deleteJob(id);
			goto('/');
		} catch {
			alert('Failed to delete job.');
			deleting = false;
		}
	}
</script>

<button
	onclick={handleDelete}
	disabled={deleting}
	class="rounded-lg border border-red-300 px-4 py-1.5 text-sm font-medium text-red-600 hover:bg-red-50 disabled:opacity-50"
>
	{deleting ? 'Deleting…' : 'Delete job'}
</button>
