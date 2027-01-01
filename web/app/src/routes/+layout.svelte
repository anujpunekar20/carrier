<script lang="ts">
	import '../app.css';

	import { onMount } from 'svelte';
	import { navigating, page } from '$app/state';
	import { afterNavigate, invalidate, preloadCode } from '$app/navigation';
	import { failure, goTo, logout, onWaking, signInHref, wake, WAKING } from '$lib/api';
	import { onArrival, reload, track, working } from '$lib/reload';
	import Footer from '$lib/components/Footer.svelte';
	import Problem from '$lib/components/Problem.svelte';
	import { signInProblem } from '../hooks.client';

	let { children, data } = $props();

	let waking = $state(false);
	let problem = $state('');
	let signingIn = false;
	const leaving = $derived(
		!!navigating.to && navigating.to.url.pathname !== navigating.from?.url.pathname
	);

	// Before the page knows that the visitor is signed out, but not once there is a new account: the
	// state comes back with the Back button.
	const accountDeleted = $derived(
		page.state.deletedUser && (!data.user || data.user.id === page.state.deletedUser)
	);

	// Every page's title, only here: one set by a page would stay after leaving it.
	const title = $derived.by(() => {
		if (page.error) return 'Something went wrong · Carrier';
		const { job } = page.data;
		switch (page.route.id) {
			case '/jobs/[id]':
				return `${job ? `${job.title} at ${job.company}` : 'Job not available'} · Carrier`;
			case '/resume':
				return 'Resume · Carrier';
			case '/account':
				return 'Account · Carrier';
			case '/privacy':
				return 'Privacy · Carrier';
			case '/terms':
				return 'Terms · Carrier';
			case '/[...path]':
				return 'Page not found · Carrier';
			default:
				return 'Carrier · Tech jobs in one list'; // as in app.html
		}
	});

	// Each page's code comes from the same server, and SvelteKit doesn't retry it. Get it all while
	// the server is awake, so that only data has to wait. A new page belongs in this list.
	onMount(() => {
		document.getElementById('loading')?.remove();

		for (const path of ['/', '/jobs/1', '/resume', '/account', '/privacy', '/terms'])
			preloadCode(path).catch(() => {});

		// Later, because screen readers announce only what appears in a status area they know.
		if (signInProblem) setTimeout(() => (problem = signInProblem), 100);
	});

	afterNavigate(onArrival);
	$effect(() => onWaking((on) => (waking = on)));
	$effect.pre(() => {
		goTo(navigating.to?.url ?? page.url);
		problem = ''; // it was about the page before
	});

	async function signOut() {
		try {
			await track(logout());
		} catch (e) {
			problem = failure(e, "Couldn't sign out. Please try again.");
			return;
		}
		await reload();
	}

	/** Only the check: loading the whole page again would drop notes being typed. */
	function checkSignIn() {
		// The check is under way already. On the way to another page, reload() starts a new one.
		if ($working && !navigating.to) return;
		reload(() => invalidate((url) => url.pathname.endsWith('/auth/me')));
	}

	// Sign-in links leave the site, so a sleeping server would show the host's error page.
	// This runs before SvelteKit sees the click, for every sign-in link on the page.
	async function onclickcapture(e: MouseEvent) {
		problem = '';
		if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		const link = (e.target as Element).closest<HTMLAnchorElement>('a[href^="/api/v1/auth/google"]');
		if (!link) return;
		e.preventDefault();
		if (signingIn) return;
		signingIn = true;
		const { href } = link;
		try {
			await track(wake());
			location.href = href;
		} catch (err) {
			const { name, message } = err as Error;
			if (name !== 'AbortError') problem = message;
		}
		signingIn = false;
	}
</script>

<svelte:head><title>{title}</title></svelte:head>

<svelte:document {onclickcapture} />

<div class="flex min-h-screen flex-col bg-gray-50">
	<header
		class="fixed top-0 right-0 left-0 z-10 flex min-h-[63px] items-center justify-between gap-3 border-b border-gray-200 bg-white px-page py-4"
	>
		<a href="/" class="text-xl font-semibold tracking-tight text-gray-900">Carrier</a>
		{#if data.user}
			<div class="flex min-w-0 items-center gap-3 text-sm text-gray-700">
				<a href="/resume" class="font-medium hover:text-gray-900 hover:underline">Resume</a>
				<a href="/account" class="truncate hover:text-gray-900 hover:underline">
					<span class="sr-only">Account:</span>
					{data.user.name || data.user.email}
				</a>
				<button
					onclick={signOut}
					class="shrink-0 rounded-lg border border-gray-300 px-3 py-1 text-xs font-medium hover:bg-gray-50"
				>
					Sign out
				</button>
			</div>
		{:else if data.userError}
			<p class="text-right text-sm text-gray-700">
				<span role="alert">
					{#key data.userError}Couldn't check your sign-in.{/key}
				</span>
				<button onclick={checkSignIn} class="font-medium text-blue-600 hover:underline">
					Try again
				</button>
			</p>
		{:else}
			<a
				href={signInHref(page.url)}
				data-sveltekit-reload
				class="rounded-lg border border-gray-300 px-3 py-1 text-sm font-medium text-gray-700 hover:bg-gray-50"
			>
				Sign in with Google
			</a>
		{/if}
		{#if navigating.to || $working}
			<div class="loading-bar"></div>
		{/if}
	</header>
	<main
		class="mx-auto w-full max-w-5xl grow px-page py-8 pt-20"
		class:outdated={leaving}
		aria-busy={leaving}
	>
		{#if page.data.problem}
			<Problem problem={page.data.problem} />
		{:else}
			{@render children()}
		{/if}
	</main>
	<Footer />
	<!-- always here, so that screen readers announce the text when it appears -->
	<div
		role="status"
		class="pointer-events-none fixed inset-x-4 bottom-[calc(var(--bottom)+1rem)] z-10"
	>
		{#if waking || problem || accountDeleted}
			<p
				id="line"
				class="mx-auto w-fit rounded-lg bg-gray-900 px-4 py-2 text-sm text-white shadow-lg"
			>
				{waking ? WAKING : problem || 'Your account is deleted.'}
			</p>
		{/if}
	</div>
</div>
