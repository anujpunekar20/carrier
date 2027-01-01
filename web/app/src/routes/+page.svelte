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

	const changing = $derived(
		!!navigating.to && navigating.to.url.pathname === navigating.from?.url.pathname
	);
	const pastEnd = $derived(!!data.result?.total && !data.result.jobs.length);

	async function onPage(page: number) {
		const next = navigating.to?.url;
		if (next?.pathname === '/' && data.result) {
			// The list still loading may be another one, on another page and with fewer pages.
			const from = Number(next.searchParams.get('page')) || 1;
			page = Math.min(page, page > data.result.page ? from + 1 : from);
		}
		await goto(buildUrl({ page }), { replaceState: true, keepFocus: true });
		if (!data.result || !pastEnd || navigating.to) return;
		const last = Math.ceil(data.result.total / data.result.limit);
		if (page > last) onPage(last);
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

	<div class="flex flex-col gap-6" class:outdated={changing} aria-busy={changing}>
		{#if data.failed}
			<Problem problem={data.failed} browse={false} />
		{:else if pastEnd}
			<p class="py-16 text-center text-gray-500">
				There are no jobs on this page.
				<a href={buildUrl({ page: 1 })} class="font-medium text-blue-600 hover:underline">
					Go to page 1
				</a>
			</p>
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
</div>
