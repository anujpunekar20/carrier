<script lang="ts">
	import { onDestroy, tick } from 'svelte';
	import { page } from '$app/state';
	import { deleteResume, saveResume, signInHref } from '$lib/api';
	import { extractPdfText, ReaderError } from '$lib/pdf';
	import { scrub } from '$lib/scrub';
	import type { PageData } from './$types';

	const MAX_CHARS = 20000; // keep in sync with internal/resume MaxChars
	const MAX_PDF_BYTES = 5 * 1024 * 1024;

	let { data }: { data: PageData } = $props();

	// writable $derived: re-derive when the page data changes, local assignments override
	let saved = $derived(data.resume?.text ?? '');
	let text = $derived(saved);
	let busy = $state<'' | 'saving' | 'deleting'>('');
	let reading = $state.raw<File>(); // the PDF whose text may still replace the box
	let error = $state('');
	let done = $state<'' | 'saved' | 'deleted'>('');
	let box = $state<HTMLTextAreaElement>();

	let count = $derived([...text].length);

	// Every new action drops the last message and any PDF still being read.
	function reset() {
		reading = undefined;
		error = '';
		done = '';
	}
	onDestroy(reset);

	async function pickPdf(e: Event & { currentTarget: HTMLInputElement }) {
		const file = e.currentTarget.files?.[0];
		e.currentTarget.value = ''; // so picking the same file again fires change
		if (!file) return;
		reset();
		if (file.size > MAX_PDF_BYTES) {
			error = 'PDF must be 5 MB or smaller.';
			return;
		}
		reading = file;
		try {
			const raw = await extractPdfText(file);
			if (reading !== file) return;
			const clean = scrub(raw, data.user?.name);
			if (clean.trim()) text = clean;
			else error = 'No text found. This may be a scanned PDF. Paste your resume instead.';
		} catch (e) {
			if (reading !== file) return;
			error =
				e instanceof ReaderError
					? "Couldn't load the PDF reader. Reload the page and try again."
					: "Couldn't read this PDF. Paste your resume instead.";
		}
		reading = undefined;
	}

	function onInput(e: Event & { currentTarget: HTMLTextAreaElement }) {
		reset();
		// Undo and redo can bring back text the scrubber removed.
		const scrubbed = ['insertFromPaste', 'insertFromDrop', 'historyUndo', 'historyRedo'];
		if (!scrubbed.includes((e as unknown as InputEvent).inputType)) return;
		const el = e.currentTarget;
		const clean = scrub(el.value, data.user?.name);
		if (clean === el.value) return;
		const caret = scrub(el.value.slice(0, el.selectionStart), data.user?.name).length;
		// Set directly: if the paste was removed whole, text is unchanged and wouldn't re-render.
		el.value = text = clean;
		el.setSelectionRange(caret, caret);
	}

	function cancel() {
		reset();
		text = saved;
	}

	async function save() {
		reset();
		busy = 'saving';
		try {
			text = saved = (await saveResume(text)).text;
			done = 'saved';
		} catch (e) {
			error = (e as Error).message;
		}
		busy = '';
	}

	async function remove() {
		reset();
		busy = 'deleting';
		try {
			await deleteResume();
			text = saved = '';
			done = 'deleted';
		} catch (e) {
			error = (e as Error).message;
		}
		busy = '';
		if (done) {
			await tick();
			box?.focus(); // the delete button is gone
		}
	}

	const secondary =
		'rounded-lg border border-gray-300 px-3 py-1.5 text-sm text-gray-700 hover:bg-gray-50 disabled:opacity-50';
</script>

<div class="flex flex-col gap-6">
	<h1 class="text-2xl font-bold text-gray-900">Resume</h1>

	{#if !data.user}
		<p class="max-w-prose text-gray-700">
			Add your resume to sort jobs by how well they match it. Your browser reads the PDF and removes
			the emails, phone numbers and links it finds, and you check the text before anything is saved.
			The saved text is stored in Carrier and sent to Voyage AI to match jobs.
		</p>
		<div>
			<a
				href={signInHref(page.url)}
				data-sveltekit-reload
				class="inline-block rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700"
			>
				Sign in to add your resume
			</a>
		</div>
	{:else}
		<div
			class="flex flex-col gap-5 rounded-xl border border-gray-200 bg-white p-6 text-sm shadow-sm"
		>
			<div class="flex flex-col gap-2">
				<label for="resume-pdf" class="font-medium text-gray-700"
					>Fill from a PDF (up to 5 MB)</label
				>
				<input
					id="resume-pdf"
					type="file"
					accept="application/pdf"
					onchange={pickPdf}
					disabled={!!busy}
					class="text-gray-500 file:mr-3 file:rounded-lg file:border file:border-solid file:border-gray-300 file:bg-white file:px-3 file:py-1.5 file:text-gray-700 hover:file:bg-gray-50 disabled:opacity-50"
				/>
			</div>

			<div class="flex flex-col gap-2">
				<label for="resume-text" class="font-medium text-gray-700">Resume text</label>
				<!-- autocomplete and spellcheck off: browsers can store or upload the text for them -->
				<textarea
					id="resume-text"
					bind:this={box}
					bind:value={text}
					oninput={onInput}
					readonly={!!busy}
					rows={20}
					autocomplete="off"
					spellcheck="false"
					placeholder="Paste your resume, or choose a PDF above…"
					aria-describedby="resume-note resume-count"
					class="rounded-lg border border-gray-300 px-3 py-2 focus:border-blue-500 focus:outline-none"
				></textarea>
				<span
					id="resume-count"
					class="text-xs {count > MAX_CHARS ? 'text-red-600' : 'text-gray-500'}"
				>
					{count}/{MAX_CHARS}
				</span>
			</div>

			<p id="resume-note" class="text-gray-600">
				Check for your name, address and anything else you don't want to share. This text is stored
				in Carrier and sent to Voyage AI to match jobs. Voyage doesn't keep it or train on it. Read
				the
				<!-- a new tab, so that text not saved yet stays -->
				<a href="/privacy" target="_blank" class="text-blue-600 underline"
					>privacy page<span class="sr-only"> (opens in a new tab)</span></a
				>.
			</p>

			<div class="flex flex-wrap items-center gap-3">
				<button
					onclick={save}
					disabled={!!busy || !!reading || !text.trim() || count > MAX_CHARS}
					class="rounded-lg bg-blue-600 px-4 py-1.5 font-medium text-white hover:bg-blue-700 disabled:opacity-50"
				>
					{busy === 'saving' ? 'Saving…' : 'Save and match'}
				</button>
				<button onclick={cancel} disabled={!!busy} class={secondary}>Cancel</button>
				<div aria-live="polite">
					{#if error}
						<p class="text-red-600">{error}</p>
					{:else if reading}
						<p class="text-gray-600">Reading PDF…</p>
					{:else if done === 'saved'}
						<p class="text-gray-600">
							Resume saved
							<a href="/?sort=fit" class="font-medium text-blue-600 hover:underline">
								See best fit jobs
							</a>
						</p>
					{:else if done === 'deleted'}
						<p class="text-gray-600">Resume deleted.</p>
					{/if}
				</div>
			</div>

			{#if saved}
				<details class="border-t border-gray-100 pt-5">
					<summary class="w-fit cursor-pointer text-gray-700 hover:text-gray-900">
						Delete resume
					</summary>
					<div class="mt-3 flex flex-wrap items-center gap-3">
						<span class="text-gray-600">Delete your saved resume? This can't be undone.</span>
						<button
							onclick={remove}
							disabled={!!busy}
							class="rounded-lg border border-red-300 px-3 py-1.5 text-red-700 hover:bg-red-50 disabled:opacity-50"
						>
							{busy === 'deleting' ? 'Deleting…' : 'Yes, delete it'}
						</button>
					</div>
				</details>
			{/if}
		</div>
	{/if}
</div>
