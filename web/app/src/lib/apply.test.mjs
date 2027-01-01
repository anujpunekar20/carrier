import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { applyLabel, sourceName } from './apply.ts';

const label = (source) => applyLabel(source).join(' ');

test('company pages', () => {
	for (const s of ['greenhouse', 'lever', 'ashby']) assert.equal(label(s), 'Apply on company site');
});

test('job boards, by their proper names', () => {
	assert.equal(label('hackernews'), 'View on Hacker News');
	assert.equal(label('weworkremotely'), 'View on We Work Remotely');
});

test('a source that is not known yet', () => {
	assert.equal(label('somethingnew'), 'View job posting');
	assert.equal(label(''), 'View job posting');
});

test('every source in the filter has a name', () => {
	const filter = readFileSync(new URL('./components/FilterBar.svelte', import.meta.url), 'utf8');
	const sources = filter.match(/const sources = \[([^\]]+)\]/)[1].match(/\w+/g);
	assert.ok(sources.length);
	for (const s of sources) assert.notEqual(sourceName(s), s, s);
});
