<script lang="ts">
	import { afterNavigate, beforeNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { sourceName } from '$lib/apply';

	// Keep in sync with the scrapers registered in cmd/scraper/main.go.
	const sources = [
		'greenhouse',
		'lever',
		'ashby',
		'remotive',
		'jobicy',
		'himalayas',
		'arbeitnow',
		'weworkremotely'
	];

	type Filters = {
		company: string;
		region: string;
		source: string;
		status: string;
		employment_type: string;
		sort: string;
		senior: string; // 'show' includes senior roles; '' hides them (default)
	};

	let {
		company = '',
		region = '',
		source = '',
		status = '',
		employment_type = '',
		sort = '',
		senior = '',
		onchange
	}: Partial<Filters> & { onchange: (filters: Filters) => void } = $props();

	const fromUrl = () => ({ company, region, source, status, employment_type, sort, senior });

	let f = $state(fromUrl());
	let companyInput: HTMLInputElement;

	// Follow the URL after every navigation, even one that only cancelled a filter
	// change and so left the props as they were.
	afterNavigate(({ type }) => {
		if (type === 'enter') return;
		const typing = type === 'goto' && document.activeElement === companyInput;
		f = { ...fromUrl(), ...(typing && { company: f.company }) };
	});

	// Going back drops a half-typed company first: SvelteKit blurs the field, and the
	// change event would send the user forward again.
	beforeNavigate(({ type }) => {
		if (type === 'popstate') f = fromUrl();
	});

	function emit() {
		onchange({ ...f });
	}

	function toggleSenior(e: Event) {
		f.senior = (e.currentTarget as HTMLInputElement).checked ? '' : 'show';
		emit();
	}

	const field =
		'rounded-lg border border-gray-300 px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none';
</script>

<div class="flex flex-wrap items-center gap-2">
	<input
		type="text"
		bind:this={companyInput}
		bind:value={f.company}
		onchange={emit}
		maxlength="200"
		placeholder="Company"
		aria-label="Company"
		class={field}
	/>
	<select bind:value={f.region} onchange={emit} aria-label="Location" class={field}>
		<option value="">Anywhere</option>
		<option value="india">India</option>
		<option value="remote">Remote</option>
		<option value="india_remote">India + Remote</option>
	</select>
	<select bind:value={f.source} onchange={emit} aria-label="Source" class={field}>
		<option value="">All sources</option>
		{#each sources as s (s)}
			<option value={s}>{sourceName(s)}</option>
		{/each}
	</select>
	<!-- status or sort: in use, though the sign-in check has failed since -->
	{#if page.data.user || status || sort}
		<select bind:value={f.status} onchange={emit} aria-label="My jobs" class={field}>
			<option value="">All jobs</option>
			<option value="any">Any tracked</option>
			<option value="saved">Saved</option>
			<option value="applied">Applied</option>
			<option value="interview">Interview</option>
			<option value="offer">Offer</option>
			<option value="rejected">Rejected</option>
		</select>
		<select bind:value={f.sort} onchange={emit} aria-label="Sort" class={field}>
			<option value="">Newest</option>
			<option value="fit">Best fit</option>
		</select>
	{/if}
	<select bind:value={f.employment_type} onchange={emit} aria-label="Employment type" class={field}>
		<option value="">All types</option>
		<option value="full-time">Full-time</option>
		<option value="part-time">Part-time</option>
		<option value="contract">Contract</option>
	</select>
	<label class="flex items-center gap-1.5 text-sm text-gray-700">
		<!-- f.senior keeps the visitor's choice for when the status filter is cleared -->
		<input
			type="checkbox"
			checked={!f.status && f.senior !== 'show'}
			disabled={!!f.status}
			onchange={toggleSenior}
		/>
		Hide senior roles{f.status ? " (doesn't apply to your jobs)" : ''}
	</label>
</div>
