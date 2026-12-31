<script lang="ts">
	import { goto } from '$app/navigation';
	import { navigating } from '$app/state';
	import SearchBar from '$lib/components/SearchBar.svelte';
	import FilterBar from '$lib/components/FilterBar.svelte';
	import JobCard from '$lib/components/JobCard.svelte';
	import Pagination from '$lib/components/Pagination.svelte';
	import Problem from '$lib/components/Problem.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	function buildUrl(overrides: Record<string, string | number | undefined>) {
		// A list still loading is what the visitor asked for last: keep its search and filters.
		const next = navigating.to?.url;
		const base = next?.pathname === '/' ? Object.fromEntries(next.searchParams) : data.params;
		const p = { ...base, ...overrides };
		const parts: string[] = [];
		for (const [k, v] of Object.entries(p)) {
			if (v !== undefined && v !== '') parts.push(`${k}=${encodeURIComponent(String(v))}`);
		}
		return parts.length ? `/?${parts.join('&')}` : '/';
	}

	function onSearch(q: string) {
		goto(buildUrl({ q, page: 1 }), { replaceState: true, keepFocus: true });
	}

	function onFilter(filters: {
		company: string;
		region: string;
		source: string;
		status: string;
		employment_type: string;
		sort: string;
		senior: string;
	}) {
		goto(buildUrl({ ...filters, page: 1 }), { replaceState: true, keepFocus: true });
	}

	function onPage(page: number) {
		goto(buildUrl({ page }), { replaceState: true, keepFocus: true });
	}
</script>

<div class="flex flex-col gap-6">
	<SearchBar value={data.params.q} onsubmit={onSearch} />
	<FilterBar
		company={data.params.company}
		region={data.params.region}
		source={data.params.source}
		status={data.params.status}
		employment_type={data.params.employment_type}
		sort={data.params.sort}
		senior={data.params.senior}
		onchange={onFilter}
	/>

	{#if data.params.sort === 'fit' && data.result && data.result.sort !== 'fit'}
		<a href="/resume" class="w-fit text-sm font-medium text-blue-600 hover:underline">
			Add your resume to sort by fit
		</a>
	{/if}

	{#if data.failed}
		<Problem problem={data.failed} browse={false} />
	{:else if data.result.jobs.length === 0}
		<p class="py-16 text-center text-gray-400">No jobs found. Try adjusting your filters.</p>
	{:else}
		<div class="flex flex-col gap-3">
			{#each data.result.jobs as job (job.id)}
				<JobCard {job} />
			{/each}
		</div>

		<Pagination
			page={data.result.page}
			total={data.result.total}
			limit={data.result.limit}
			onpage={onPage}
		/>
	{/if}
</div>
