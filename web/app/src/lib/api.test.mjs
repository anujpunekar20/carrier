import { beforeEach, test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
	deleteAccount,
	deleteApplication,
	deleteResume,
	failure,
	getJob,
	getResume,
	goTo,
	isElsewhere,
	me,
	onWaking,
	saveApplication,
	stopWaiting,
	wake
} from './api.ts';

const FAILED = "Carrier isn't responding. Please try again in a few minutes.";
const ASLEEP = 'Carrier was asleep. Please try again in a minute.';
const OFFLINE = "You're offline. Check your connection and try again.";
const WRONG = 'Something went wrong. Please try again.';
const BUSY = 'Too many requests. Please try again in a few minutes.';

const page = (path) => new URL(path, 'http://carrier.test');
const json = (status, body) => () => new Response(JSON.stringify(body), { status });
const html = (status) => () => new Response('<h1>Not ready</h1>', { status });
const noConnection = () => {
	throw new TypeError('Failed to fetch');
};
const job = json(200, { id: 1 });

/** Answers calls in order, repeating the last answer. 'silent' answers only when aborted. */
function server(...answers) {
	const fetch = async (url, init) => {
		const answer = answers[Math.min(fetch.calls, answers.length - 1)];
		fetch.calls++;
		if (answer !== 'silent') return answer();
		return new Promise((_, reject) => {
			init.signal.addEventListener('abort', () => reject(init.signal.reason));
		});
	};
	fetch.calls = 0;
	return fetch;
}

const settle = () => new Promise((resolve) => setImmediate(resolve));

/** Lets fake seconds pass, with time for promises after each. */
async function pass(t, seconds) {
	await settle();
	for (let i = 0; i < seconds; i++) {
		t.mock.timers.tick(1000);
		await settle();
	}
}

/** Records how a request ends, so a test can look while it runs. */
function track(promise) {
	const got = { done: false };
	promise.then(
		(value) => Object.assign(got, { done: true, value }),
		(error) => Object.assign(got, { done: true, error })
	);
	return got;
}

function setOnline(value) {
	Object.defineProperty(globalThis.navigator, 'onLine', { value, configurable: true });
}

let line; // every change of the "waking up" line

beforeEach((t) => {
	t.mock.timers.enable({ apis: ['setTimeout'] });
	setOnline(true);
	goTo(page('/'));
	line = [];
	onWaking((on) => line.push(on));
	assert.deepEqual(line.splice(0), [false], 'nothing left over from the last test');
});

for (const [name, answer] of Object.entries({
	'no connection': noConnection,
	'a 502': html(502),
	'a 503': html(503),
	'a 504': html(504),
	'a gateway error in JSON that is not ours': json(503, { message: 'starting' }),
	'a gateway error that is JSON null': json(502, null),
	'a 200 that is not JSON': html(200)
})) {
	test(`GET retries after ${name}`, async (t) => {
		const fetch = server(answer, answer, job);
		const got = track(getJob(1, fetch, page('/')));
		await pass(t, 0);
		assert.deepEqual(line, [true]);
		await pass(t, 3);
		assert.deepEqual(got.value, { id: 1 });
		assert.equal(fetch.calls, 3);
		assert.deepEqual(line, [true, false], 'announced once');
	});
}

for (const [status, error, shown = error] of [
	[400, 'invalid id'],
	[404, 'job not found'],
	[429, 'too many requests'],
	[500, 'internal server error', WRONG],
	[502, 'matching failed'],
	[503, 'resume matching is not configured'],
	[429, '', BUSY]
]) {
	test(`GET does not retry our own ${status} "${error}"`, async (t) => {
		const fetch = server(json(status, { error }));
		const got = track(getJob(1, fetch, page('/')));
		await pass(t, 100);
		assert.equal(got.error.message, shown);
		assert.equal(got.error.status, status);
		assert.equal(fetch.calls, 1);
		assert.deepEqual(line, []);
	});
}

for (const [status, message] of [
	[400, WRONG],
	[401, WRONG],
	[404, WRONG],
	[429, BUSY],
	[500, WRONG]
]) {
	test(`a ${status} that is not ours: no retry, and not taken for Carrier's answer`, async (t) => {
		const fetch = server(html(status));
		const got = track(getJob(1, fetch, page('/')));
		await pass(t, 100);
		assert.equal(got.error.message, message);
		assert.equal(got.error.status, undefined);
		assert.equal(fetch.calls, 1);
		assert.deepEqual(line, []);

		// "no resume" and "signed out" would be wrong
		await assert.rejects(getResume(server(html(status)), page('/')), { message });
		await assert.rejects(me(server(html(status))), { message });

		t.mock.method(globalThis, 'fetch', fetch);
		await assert.rejects(wake(), { message });
		await assert.rejects(deleteResume(), { message });
		await assert.rejects(saveApplication(1, {}), (e) => failure(e, 'Failed to save') === message);
	});
}

test('deleting the account: asked once, and a lost answer has no status', async (t) => {
	for (const answer of [noConnection, html(503), html(500)]) {
		const fetch = server(answer);
		t.mock.method(globalThis, 'fetch', fetch);
		await assert.rejects(deleteAccount(1), (e) => e.status === undefined);
		assert.equal(fetch.calls, 1);
	}
	t.mock.method(globalThis, 'fetch', server(json(500, { error: 'internal server error' })));
	await assert.rejects(deleteAccount(1), (e) => e.status === 500);
});

test('the page shown before the app starts uses the same words', () => {
	const html = readFileSync(new URL('../app.html', import.meta.url), 'utf8');
	assert.match(html, new RegExp(`<h1>${WRONG}</h1>`));
});

test('failure: the fallback, or a sentence that says more', () => {
	const error = (message, status) => Object.assign(new Error(message), { status });
	assert.equal(failure(error('job not found', 404), 'Failed'), 'Failed');
	assert.equal(failure(error(WRONG, 500), 'Failed'), 'Failed');
	assert.equal(failure(error('Slow down.', 429), 'Failed'), 'Slow down.');
	assert.match(
		failure(error('sign in required', 401), 'Failed'),
		/^You're signed out\. Sign in again/
	);
	assert.equal(failure(error(OFFLINE), 'Failed'), OFFLINE);
});

test('isElsewhere: another page or other filters, not another fragment', () => {
	goTo(page('/?q=go'));
	assert.equal(isElsewhere(page('/?q=go#x')), false);
	assert.equal(isElsewhere(page('/?q=rust')), true);
	assert.equal(isElsewhere(page('/jobs/1')), true);
});

test('GET waits longer each time and gives up after 90 seconds', async (t) => {
	const fetch = server(html(502));
	const got = track(getJob(1, fetch, page('/')));
	const at = [];
	for (let s = 0; s < 89; s++) {
		const before = fetch.calls;
		await pass(t, s ? 1 : 0);
		if (fetch.calls > before || !s) at.push(s);
	}
	assert.deepEqual(at.slice(0, 6), [0, 1, 3, 7, 15, 23]);
	assert.equal(got.done, false);
	await pass(t, 2);
	assert.equal(got.error.message, FAILED);
	assert.deepEqual(line, [true, false]);
	const { calls } = fetch;
	await pass(t, 100);
	assert.equal(fetch.calls, calls, 'no tries left behind');
});

test('GET that never answers shows the line after 4 seconds and gives up after 90', async (t) => {
	const fetch = server('silent');
	const got = track(getJob(1, fetch, page('/')));
	await pass(t, 3);
	assert.deepEqual(line, []);
	await pass(t, 1);
	assert.deepEqual(line, [true]);
	await pass(t, 85);
	assert.equal(got.done, false);
	await pass(t, 1);
	assert.equal(got.error.message, FAILED);
	assert.equal(fetch.calls, 1);
	assert.deepEqual(line, [true, false]);
});

test('a body that never ends counts as no answer', async (t) => {
	const fetch = async (url, { signal }) => ({
		ok: true,
		status: 200,
		json: () =>
			new Promise((_, reject) => signal.addEventListener('abort', () => reject(signal.reason)))
	});
	const got = track(getJob(1, fetch, page('/')));
	await pass(t, 90);
	assert.equal(got.error.message, FAILED);
	assert.deepEqual(line, [true, false]);
});

test('a fast GET never shows the line', async (t) => {
	const got = track(getJob(1, server(job), page('/')));
	await pass(t, 100);
	assert.deepEqual(got.value, { id: 1 });
	assert.deepEqual(line, []);
});

test('the line stays while at least one GET waits', async (t) => {
	track(getJob(1, server(html(502), job), page('/')));
	track(getJob(2, server(html(502), html(502), job), page('/')));
	await pass(t, 2);
	assert.deepEqual(line, [true]);
	await pass(t, 1);
	assert.deepEqual(line, [true, false]);
});

for (const [name, answer] of [
	['a result', job],
	['an error', json(404, { error: 'job not found' })]
]) {
	test(`when one GET gets ${name}, the others try at once`, async (t) => {
		// Both ask after 0, 1, 3 and 7 seconds; the second would then pause until 15.
		const first = server(html(502), html(502), html(502), 'silent');
		const second = server(html(502), html(502), html(502), html(502), job);
		let answerFirst;
		track(
			getJob(1, (...args) =>
				first.calls < 3 ? first(...args) : new Promise((r) => (answerFirst = r))
			)
		);
		const got = track(getJob(1, second, page('/')));
		await pass(t, 8);
		assert.equal(second.calls, 4);
		answerFirst(answer());
		await settle();
		assert.deepEqual(got.value, { id: 1 });
		assert.deepEqual(line, [true, false]);
		await pass(t, 100);
		assert.equal(second.calls, 5, 'no try left behind');
	});
}

test('offline: no retry, and the server is not blamed', async (t) => {
	setOnline(false);
	const fetch = server(noConnection);
	const read = track(getJob(1, fetch, page('/')));
	await pass(t, 100);
	assert.equal(read.error.message, OFFLINE);
	assert.equal(fetch.calls, 1);
	assert.deepEqual(line, []);

	t.mock.method(globalThis, 'fetch', fetch);
	await assert.rejects(saveApplication(1, {}), { message: OFFLINE });
});

test('going offline while waiting stops the retries', async (t) => {
	const got = track(getJob(1, server(noConnection), page('/')));
	await pass(t, 2);
	setOnline(false);
	await pass(t, 1);
	assert.equal(got.error.message, OFFLINE);
	assert.deepEqual(line, [true, false]);
});

test('going to another page stops the retries and takes the line away', async (t) => {
	for (const answer of [html(502), 'silent']) {
		line = [];
		goTo(page('/jobs/1'));
		const fetch = server(answer);
		const got = track(getJob(1, fetch, page('/jobs/1')));
		await pass(t, 5);
		assert.deepEqual(line, [true]);
		goTo(page('/jobs/1'));
		assert.deepEqual(line, [true], 'the same page changes nothing');
		goTo(page('/jobs/2'));
		await settle();
		assert.equal(got.error.name, 'AbortError');
		assert.deepEqual(line, [true, false]);
		const { calls } = fetch;
		await pass(t, 100);
		assert.equal(fetch.calls, calls);
	}
});

test('stopWaiting stops GETs for the page the visitor stays on', async (t) => {
	const fetch = server(html(502));
	const got = track(getJob(1, fetch, page('/')));
	const check = track(me(server('silent'), page('/')));
	await pass(t, 5);
	stopWaiting();
	await settle();
	assert.equal(got.error.name, 'AbortError');
	assert.equal(check.error.name, 'AbortError');
	assert.deepEqual(line, [true, false]);
	const { calls } = fetch;
	await pass(t, 100);
	assert.equal(fetch.calls, calls);
});

test('a preload tries once and never shows the line', async (t) => {
	const fetch = server(html(502));
	const got = track(getJob(1, fetch, page('/jobs/1')));
	track(getJob(2, server('silent'), page('/jobs/2')));
	await pass(t, 100);
	assert.ok(got.error);
	assert.equal(fetch.calls, 1);
	assert.deepEqual(line, []);
});

test('a preload still waiting when its link is clicked is waited for', async (t) => {
	const got = track(getJob(1, server('silent'), page('/jobs/1')));
	await pass(t, 5);
	assert.deepEqual(line, []);
	goTo(page('/jobs/1'));
	assert.deepEqual(line, [true]);
	assert.equal(got.done, false);
	goTo(page('/'));
	await settle();
	assert.equal(got.error.name, 'AbortError');
});

test('me: retries, and is null on 401', async (t) => {
	const fetch = server(html(502), json(401, { error: 'sign in required' }));
	const got = track(me(fetch));
	await pass(t, 1);
	assert.equal(got.value, null);
	assert.equal(fetch.calls, 2);
});

test('me: for a preload tries once and never shows the line', async (t) => {
	const fetch = server(html(502));
	const got = track(me(fetch, page('/jobs/1')));
	await pass(t, 100);
	assert.equal(got.error.message, FAILED);
	assert.equal(fetch.calls, 1);
	assert.deepEqual(line, []);
});

test('me: without a page is not tied to one, and never throws an empty message', async (t) => {
	const got = track(me(server(html(502))));
	goTo(page('/jobs/1'));
	await pass(t, 89);
	assert.equal(got.done, false);
	await pass(t, 1);
	assert.equal(got.error.message, FAILED);
	await assert.rejects(me(server(html(500))), (e) => e.message.length > 0);
});

test('getResume: is null on 404', async () => {
	assert.equal(await getResume(server(json(404, { error: 'not found' })), page('/')), null);
});

test('wake: waits for the server, and stops if the visitor goes elsewhere', async (t) => {
	const fetch = t.mock.method(globalThis, 'fetch', server(html(502), json(401, { error: 'no' })));
	const woken = track(wake());
	await pass(t, 1);
	assert.equal(woken.done, true);
	assert.equal(woken.error, undefined);
	assert.deepEqual(line, [true, false]);

	fetch.mock.mockImplementation(server(html(502)));
	const left = track(wake());
	await pass(t, 1);
	goTo(page('/jobs/1'));
	await settle();
	assert.equal(left.error.name, 'AbortError');
});

for (const status of [429, 500, 503]) {
	test(`wake: our own ${status} means the server is awake`, async (t) => {
		t.mock.method(globalThis, 'fetch', server(json(status, { error: 'no' })));
		await wake();
	});
}

test('wake: rejects if the server never answers', async (t) => {
	t.mock.method(globalThis, 'fetch', server(html(502)));
	const got = track(wake());
	await pass(t, 90);
	assert.equal(got.error.message, FAILED);
});

for (const [name, answer] of Object.entries({
	'no connection': noConnection,
	'a 502': html(502),
	'a 200 that is not JSON': html(200)
})) {
	test(`a write never retries after ${name}`, async (t) => {
		const fetch = server(answer);
		t.mock.method(globalThis, 'fetch', fetch);
		const got = track(saveApplication(1, { notes: 'x' }));
		await pass(t, 100);
		assert.equal(got.error.message, ASLEEP);
		assert.equal(failure(got.error, 'Failed to save'), ASLEEP);
		assert.equal(fetch.calls, 1);
		assert.deepEqual(line, []);
	});
}

test('a write keeps the message of our own 503', async (t) => {
	const error = 'resume matching is not configured';
	t.mock.method(globalThis, 'fetch', server(json(503, { error })));
	const got = await saveApplication(1, {}).catch((e) => e);
	assert.equal(got.message, error);
	assert.equal(got.status, 503);
	assert.equal(failure(got, 'Failed to save'), 'Failed to save');
});

test('a slow write is left alone', async (t) => {
	let answer;
	const fetch = t.mock.method(globalThis, 'fetch', () => new Promise((r) => (answer = r)));
	const got = track(saveApplication(1, {}));
	await pass(t, 120);
	assert.equal(got.done, false);
	assert.equal(fetch.mock.calls[0].arguments[1].signal, undefined);
	assert.deepEqual(line, []);
	answer(job());
	await settle();
	assert.deepEqual(got.value, { id: 1 });
});

/** A server whose answers the test sends. Calls read like 'PUT 1 offer'. */
function slowServer(t) {
	const calls = [];
	const answers = [];
	t.mock.method(globalThis, 'fetch', (url, { method, body }) => {
		const { status = '' } = JSON.parse(body ?? '{}');
		calls.push(`${method} ${url.match(/jobs\/(\d+)/)[1]} ${status}`.trim());
		return new Promise((resolve) => answers.push((res = job()) => resolve(res)));
	});
	return { calls, answers };
}

test('changes to one job go one at a time, in order', async (t) => {
	const { calls, answers } = slowServer(t);
	const first = track(saveApplication(1, { status: 'applied' }));
	assert.deepEqual(calls, ['PUT 1 applied'], 'the first is sent at once');
	const second = track(deleteApplication(1));
	const third = track(saveApplication(1, { status: 'offer' }));
	await settle();
	assert.equal(calls.length, 1);
	answers[0]();
	await settle();
	assert.deepEqual([first.done, second.done, third.done], [true, false, false]);
	assert.deepEqual(calls.slice(1), ['DELETE 1']);
	answers[1](new Response(null, { status: 204 }));
	await settle();
	assert.deepEqual(calls.slice(2), ['PUT 1 offer']);
	answers[2]();
	await settle();
	assert.deepEqual(third.value, { id: 1 });
});

test('changes to different jobs do not wait for each other', async (t) => {
	const { calls, answers } = slowServer(t);
	const one = track(saveApplication(1, { status: 'offer' }));
	const two = track(saveApplication(2, { status: 'applied' }));
	assert.deepEqual(calls, ['PUT 1 offer', 'PUT 2 applied']);
	answers[1]();
	await settle();
	assert.deepEqual([one.done, two.done], [false, true]);
	answers[0](); // or the next test would wait for it
	await settle();
});

test('a change that fails keeps its own error, and the next is sent', async (t) => {
	const { calls, answers } = slowServer(t);
	const first = track(saveApplication(1, { status: 'applied' }));
	const second = track(saveApplication(1, { status: 'interview' }));
	const third = track(saveApplication(1, { status: 'offer' }));
	answers[0]();
	await settle();
	answers[1](json(404, { error: 'job not found' })());
	await settle();
	answers[2]();
	await settle();
	assert.deepEqual([first.error, third.error], [undefined, undefined]);
	assert.deepEqual([second.error.status, second.error.message], [404, 'job not found']);
	assert.deepEqual(calls, ['PUT 1 applied', 'PUT 1 interview', 'PUT 1 offer'], 'no retries');
});

test('nothing waits for changes that are done', async (t) => {
	const { calls, answers } = slowServer(t);
	for (const answer of [job(), json(500, { error: 'x' })()]) {
		const got = track(saveApplication(1, {}));
		answers.pop()(answer);
		await settle();
		assert.equal(got.done, true);
		calls.length = 0;
	}
	saveApplication(1, {});
	assert.equal(calls.length, 1, 'sent at once, so nothing was left over');
	answers.pop()();
});
