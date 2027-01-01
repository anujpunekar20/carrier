<script lang="ts">
	import { goto } from '$app/navigation';
	import { navigating } from '$app/state';
	import SearchBar from '$lib/components/SearchBar.svelte';
	import FilterBar from '$lib/components/FilterBar.svelte';
	import JobCard from '$lib/components/JobCard.svelte';
	import Pagination from '$lib/components/Pagination.svelte';
	import Problem from '$lib/components/Problem.svelte';
	import UndoBar from '$lib/components/UndoBar.svelte';
	import { reload } from '$lib/reload';
	import { applicationOf, type Application, type Job, type Removed } from '$lib/types';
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

	// What the visitor changed on this page, by job. The cards can't keep it: a new list may drop a
	// card while its request is under way.
	let changes = $state<Record<number, { at: number; application?: Application }>>({});
	let removed = $state.raw<Removed[]>([]);
	let list: HTMLElement;
	let bar: HTMLElement | undefined; // undefined once the visitor has left the page

	/** A list that was asked for before a change may not know of it. */
	function current(job: Job) {
		const change = changes[job.id];
		return change?.at >= data.asked ? change.application : applicationOf(job);
	}

	const cardLink = (id: number) => list.querySelector<HTMLElement>(`a[href="/jobs/${id}"]`);

	function setRemoved(next: Removed[]) {
		const focused = document.activeElement;
		// Undo goes. With the focus on it, the focus would fall to the top of the page.
		if (next.every((a) => a.gone) && bar?.contains(focused)) {
			const job = removed.find((a) => !a.gone);
			const card = job && cardLink(job.job_id);
			// Only the keyboard needs to see where it is. For others the page would jump.
			const preventScroll = !card || !focused?.matches(':focus-visible');
			(card ?? list).focus({ preventScroll });
		}
		removed = next;
	}

	function onChange(id: number, application?: Application, before?: Removed) {
		changes[id] = { at: performance.now(), application };
		// Otherwise the bar would be announced again, and its time would start again.
		if (before || removed.some((a) => a.job_id === id)) {
			setRemoved(removed.filter((a) => a.job_id !== id).concat(before ?? []));
		}
	}

	// Another tab may have saved a job again, or its removal didn't work. Once a list says so, undo
	// would only overwrite newer notes.
	$effect(() => {
		const tracked = new Set(data.result?.jobs.filter(current).map((job) => job.id));
		if (removed.some((a) => tracked.has(a.job_id))) {
			setRemoved(removed.filter((a) => !tracked.has(a.job_id)));
		}
	});

	function onUndone(restored: Application[], failed: Removed[], start: number) {
		if (!bar) return;
		// A job that was saved or removed again since then is newer than this answer.
		const isLast = (a: Application) => changes[a.job_id].at <= start;
		const back = restored.filter(isLast);
		for (const a of back) onChange(a.job_id, a);
		setRemoved(removed.map((a) => failed.filter(isLast).find((f) => f.job_id === a.job_id) ?? a));
		// "My jobs" without the job that came back would look as if undo hadn't worked.
		const next = navigating.to?.url;
		const mine = next ? next.searchParams.has('status') : data.params.status;
		if (mine && back.some((a) => next || !cardLink(a.job_id))) reload();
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
	{#if !data.user && !data.userError}
		<p class="text-gray-700">
			Tech jobs from many sites, in one list. Sign in to save jobs and sort them by your resume.
		</p>
	{/if}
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

	<!-- Always here, so that screen readers announce the bar. Before the list, so that it comes right
	     after the filters with the Tab key. Above the layout's line when both show. -->
	<div
		bind:this={bar}
		role="status"
		class="pointer-events-none fixed inset-x-4 bottom-[calc(var(--bottom)+1rem)] z-10 in-has-[#line]:bottom-[calc(var(--bottom)+5rem)]"
	>
		{#if removed.length && (data.user || data.userError)}
			<UndoBar {removed} onundone={onUndone} onclose={() => setRemoved([])} />
		{/if}
	</div>

	<!-- With room to scroll the page numbers out from under the bar. Always, so that they don't move
	     when it ends. -->
	<div
		bind:this={list}
		tabindex="-1"
		class="flex flex-col gap-6 pb-32 outline-none"
		class:outdated={changing}
		aria-busy={changing}
	>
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
					<JobCard
						{job}
						application={current(job)}
						removed={removed.find((a) => a.job_id === job.id)}
						onchange={(a, before) => onChange(job.id, a, before)}
					/>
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
