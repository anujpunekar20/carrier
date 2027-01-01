<script lang="ts">
	import { tick } from 'svelte';
	import { goto, replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { deleteAccount, failure, signInHref, type RequestError } from '$lib/api';
	import { track } from '$lib/reload';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();

	let confirming = $state(false);
	let busy = $state(false);
	let error = $state('');
	let opener = $state<HTMLButtonElement>();
	let confirmation = $state<HTMLDivElement>();

	async function ask() {
		error = '';
		confirming = true;
		await tick();
		confirmation?.focus(); // not the button: a held Enter key would press it
	}

	async function cancel() {
		if (busy) return;
		confirming = false;
		await tick();
		opener?.focus();
	}

	async function remove(e: MouseEvent) {
		if (busy || !data.user || e.detail > 1) return; // the second click of a double click on the first button
		busy = true;
		error = '';
		const state = { deletedUser: data.user.id };
		try {
			await track(deleteAccount(data.user.id));
			replaceState('', state); // says so at once: the job list may take a while
			await goto('/', { invalidateAll: true, state });
		} catch (e) {
			error = explain(e);
		}
		busy = false;
	}

	/** Never "sign in again": if the account is gone, that would create a new one. */
	function explain(e: unknown) {
		switch ((e as RequestError).status) {
			case undefined:
				return 'No answer from Carrier. Your account may already be deleted. Reload the page to check.';
			case 401:
				return "You're signed out. Reload the page to check.";
			case 409:
				return "You're now signed in with another account. Reload the page.";
		}
		return failure(e, "Couldn't delete your account. Please try again.");
	}

	const danger =
		'rounded-lg border border-red-300 px-3 py-1.5 text-red-700 hover:bg-red-50 aria-disabled:opacity-50';
</script>

<div class="flex flex-col gap-6">
	<h1 class="text-2xl font-bold text-gray-900">Account</h1>

	{#if !data.user}
		<div>
			<a
				href={signInHref(page.url)}
				data-sveltekit-reload
				class="inline-block rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700"
			>
				Sign in to see your account
			</a>
		</div>
	{:else}
		<div
			class="flex flex-col gap-5 rounded-xl border border-gray-200 bg-white p-6 text-sm shadow-sm"
		>
			<p class="text-gray-700">
				Signed in as <span class="font-medium wrap-anywhere">{data.user.email}</span>
			</p>

			<div class="border-t border-gray-100 pt-5">
				{#if confirming}
					<div
						bind:this={confirmation}
						role="group"
						aria-labelledby="delete-warning"
						tabindex="-1"
						class="flex flex-col gap-3"
					>
						<p id="delete-warning" class="text-gray-700">
							This permanently deletes your resume, saved jobs and notes. This can't be undone.
						</p>
						<div class="flex flex-wrap gap-3">
							<button onclick={remove} aria-disabled={busy} class={danger}>
								{page.state.deletedUser === data.user.id
									? 'Deleted'
									: busy
										? 'Deleting…'
										: 'Delete my account'}
							</button>
							<button
								onclick={cancel}
								aria-disabled={busy}
								class="rounded-lg border border-gray-300 px-3 py-1.5 text-gray-700 hover:bg-gray-50 aria-disabled:opacity-50"
							>
								Cancel
							</button>
						</div>
						{#if error}<p role="alert" class="text-red-600">{error}</p>{/if}
					</div>
				{:else}
					<button bind:this={opener} onclick={ask} class={danger}>Delete my account</button>
				{/if}
			</div>

			<p class="text-gray-600">
				Read the <a href="/privacy" class="text-blue-600 underline">privacy page</a>.
			</p>
		</div>
	{/if}
</div>
