<script lang="ts">
	let {
		company = '',
		location = '',
		source = '',
		employment_type = '',
		onchange
	}: {
		company?: string;
		location?: string;
		source?: string;
		employment_type?: string;
		onchange: (filters: {
			company: string;
			location: string;
			source: string;
			employment_type: string;
		}) => void;
	} = $props();

	let f = $state({ company, location, source, employment_type });

	function emit() {
		onchange({ ...f });
	}
</script>

<div class="flex flex-wrap gap-2">
	<input
		type="text"
		bind:value={f.company}
		onchange={emit}
		placeholder="Company"
		class="rounded-lg border border-gray-300 px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none"
	/>
	<input
		type="text"
		bind:value={f.location}
		onchange={emit}
		placeholder="Location"
		class="rounded-lg border border-gray-300 px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none"
	/>
	<input
		type="text"
		bind:value={f.source}
		onchange={emit}
		placeholder="Source"
		class="rounded-lg border border-gray-300 px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none"
	/>
	<select
		bind:value={f.employment_type}
		onchange={emit}
		class="rounded-lg border border-gray-300 px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none"
	>
		<option value="">All types</option>
		<option value="full-time">Full-time</option>
		<option value="part-time">Part-time</option>
		<option value="contract">Contract</option>
	</select>
</div>
