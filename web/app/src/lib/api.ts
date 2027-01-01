import type {
	AppStatus,
	Application,
	Job,
	ListJobsParams,
	ListJobsResult,
	Resume,
	User
} from './types';

const BASE = '/api/v1';

type Fetch = typeof fetch;

const ANSWER_MS = 4_000; // a GET without an answer for this long shows the "waking up" line
const LIMIT_MS = 90_000;
const MAX_DELAY_MS = 8_000;

const FAILED = "Carrier isn't responding. Please try again in a few minutes.";
const ASLEEP = 'Carrier was asleep. Please try again in a minute.';
const OFFLINE = "You're offline. Check your connection and try again.";
const SIGNED_OUT = "You're signed out. Sign in again in a new tab, then try again.";
export const BUSY = 'Too many requests. Please try again in a few minutes.';
export const WAKING = 'Carrier is waking up. This can take a minute.';
export const WRONG = 'Something went wrong. Please try again.';

/**
 * Has a status if Carrier answered. Without one, the message is a sentence for the visitor.
 * Final: there was an answer, even if not Carrier's, so trying again at once won't help.
 */
export type RequestError = Error & { status?: number; final?: boolean };

/** A GET that has no answer yet. */
interface Wait {
	page?: string; // the page that needs it; none if every page does
	slow: boolean;
	abort: AbortController;
	tryNow?: () => void; // ends the pause between two tries
}

const waits = new Set<Wait>();
let current: string | undefined; // the page the visitor is on or going to
let showWaking: (on: boolean) => void = () => {};
let shown = false;

const pageKey = (url: URL) => url.pathname + url.search;

// SvelteKit preloads a page when its link is pressed, which may turn out to be a swipe.
const isPreload = (w: Wait) => !!w.page && !!current && w.page !== current;

/** Whether the visitor is on, or going to, a page other than url. */
export const isElsewhere = (url: URL) => !!current && pageKey(url) !== current;

function updateLine() {
	const on = [...waits].some((w) => w.slow && !isPreload(w));
	if (on !== shown) showWaking((shown = on));
}

/** Calls show now and whenever the "waking up" line should appear or go away. */
export function onWaking(show: (on: boolean) => void) {
	showWaking = show;
	show(shown);
}

/** Tells waiting GETs where the visitor is going. Those for other pages stop. */
export function goTo(url: URL) {
	if (pageKey(url) === current) return;
	current = pageKey(url);
	for (const w of waits) if (isPreload(w)) w.abort.abort();
	updateLine();
}

/** Stops every GET that has no answer yet. */
export function stopWaiting() {
	for (const w of waits) w.abort.abort();
}

function pause(ms: number, w: Wait): Promise<void> {
	return new Promise((resolve, reject) => {
		const timer = setTimeout(resolve, ms);
		w.tryNow = () => {
			clearTimeout(timer);
			resolve();
		};
		w.abort.signal.onabort = () => {
			clearTimeout(timer);
			reject(w.abort.signal.reason);
		};
	});
}

/** Carrier answered one GET, so the others needn't finish their pause. */
function answered() {
	for (const w of waits) w.tryNow?.();
}

const noAnswer = (message: string, cause?: unknown) =>
	new Error(navigator.onLine === false ? OFFLINE : message, { cause });

/** One try. Only errors that Carrier itself answered with have a status. */
async function send<T>(fetchFn: Fetch, path: string, init: RequestInit): Promise<T> {
	const res = await fetchFn(`${BASE}${path}`, init);
	if (res.status === 204) return undefined as T;
	if (res.ok) return res.json();
	const body = await res.json().catch(() => null);
	const ours = typeof body?.error === 'string';
	if (!ours && [502, 503, 504].includes(res.status)) throw new Error(`host sent ${res.status}`);
	let message = res.status === 429 ? BUSY : WRONG;
	if (ours && body.error && res.status !== 500) message = body.error;
	const status = ours ? res.status : undefined;
	throw Object.assign(new Error(message), { status, final: true });
}

/** The free host stops an idle server and takes up to a minute to start it, so a GET waits. */
async function get<T>(fetchFn: Fetch, path: string, page?: URL | string): Promise<T> {
	const abort = new AbortController();
	const { signal } = abort;
	const wait: Wait = { page: page instanceof URL ? pageKey(page) : page, slow: false, abort };
	const markSlow = () => {
		wait.slow = true;
		updateLine();
	};
	waits.add(wait);
	const slow = setTimeout(markSlow, ANSWER_MS);
	const limit = setTimeout(() => abort.abort(noAnswer(FAILED)), LIMIT_MS);
	try {
		for (let delay = 1_000; ; delay = Math.min(delay * 2, MAX_DELAY_MS)) {
			try {
				const result = await send<T>(fetchFn, path, { signal });
				answered();
				return result;
			} catch (e) {
				signal.throwIfAborted();
				const { status, final } = e as RequestError;
				if (status) answered();
				if (final) throw e;
				// a click on a preloaded link that failed loads the page again
				if (navigator.onLine === false || isPreload(wait)) throw noAnswer(FAILED, e);
			}
			markSlow();
			await pause(delay, wait);
		}
	} finally {
		clearTimeout(slow);
		clearTimeout(limit);
		waits.delete(wait);
		updateLine();
	}
}

/** Never retried: the first try may have worked. Its failure still wakes the server. */
async function write<T>(path: string, init: RequestInit): Promise<T> {
	try {
		return await send<T>(fetch, path, init);
	} catch (e) {
		throw (e as RequestError).final ? e : noAnswer(ASLEEP, e);
	}
}

const changing = new Map<number, Promise<void>>(); // by job, until its last change has an answer

/**
 * One change at a time for each job, whichever page it comes from. Sent together, an older one could
 * reach the server last and overwrite a newer one.
 */
function inOrder<T>(job: number, send: () => Promise<T>): Promise<T> {
	const before = changing.get(job);
	const sent = before ? before.then(send) : send();
	const done = sent.then(
		() => {},
		() => {}
	);
	changing.set(job, done);
	done.then(() => {
		if (changing.get(job) === done) changing.delete(job);
	});
	return sent;
}

/** What to tell the visitor: fallback, unless the error says more. */
export function failure(e: unknown, fallback: string): string {
	const { status, message } = e as RequestError;
	// A new tab, because signing in here would drop what the visitor is doing.
	if (status === 401) return SIGNED_OUT;
	return status && status !== 429 ? fallback : message;
}

export function listJobs(
	params: ListJobsParams = {},
	fetchFn: Fetch = fetch,
	page?: URL
): Promise<ListJobsResult> {
	const q = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) {
		if (v !== undefined && v !== '') q.set(k, String(v));
	}
	const qs = q.toString();
	return get<ListJobsResult>(fetchFn, `/jobs/list${qs ? `?${qs}` : ''}`, page);
}

export function getJob(id: number, fetchFn: Fetch = fetch, page?: URL): Promise<Job> {
	return get<Job>(fetchFn, `/jobs/${id}`, page);
}

export function saveApplication(
	id: number,
	body: { status?: AppStatus; notes?: string }
): Promise<Application> {
	return inOrder(id, () =>
		write<Application>(`/jobs/${id}/application`, {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(body)
		})
	);
}

export function deleteApplication(id: number): Promise<void> {
	return inOrder(id, () => write<void>(`/jobs/${id}/application`, { method: 'DELETE' }));
}

const nullIf = (status: number) => (e: RequestError) => {
	if (e.status === status) return null;
	throw e;
};

export function getResume(fetchFn: Fetch = fetch, page?: URL): Promise<Resume | null> {
	return get<Resume>(fetchFn, '/resume', page).catch(nullIf(404));
}

export function saveResume(text: string): Promise<Resume> {
	return write<Resume>('/resume', {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ text })
	});
}

/** Succeeds if the resume is already gone. */
export async function deleteResume(): Promise<void> {
	await write<void>('/resume', { method: 'DELETE' }).catch(nullIf(404));
}

export function me(fetchFn: Fetch = fetch, page?: URL): Promise<User | null> {
	return get<User>(fetchFn, '/auth/me', page).catch(nullIf(401));
}

/**
 * Resolves once the server answers, even with an error. Rejects if it never does, or with an
 * AbortError if the visitor goes elsewhere.
 */
export async function wake(): Promise<void> {
	await get(fetch, '/auth/me', current).catch((e: RequestError) => {
		if (!e.status) throw e;
	});
}

/** Safe to repeat, so it needn't wait for as long as a silent server keeps the connection. */
export function logout(): Promise<void> {
	const signal = AbortSignal.timeout(LIMIT_MS);
	return write<void>('/auth/logout', { method: 'POST', signal });
}

/**
 * Deletes the account with this id. 409 if the visitor is signed in with another one by now. An
 * error without a status may have come after the account was deleted.
 */
export function deleteAccount(id: number): Promise<void> {
	const signal = AbortSignal.timeout(LIMIT_MS);
	return write<void>(`/auth/me?id=${id}`, { method: 'DELETE', signal });
}

export function signInHref(url: URL): string {
	return `${BASE}/auth/google?return_to=${encodeURIComponent(url.pathname + url.search)}`;
}
