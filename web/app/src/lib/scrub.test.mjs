import { test } from 'node:test';
import assert from 'node:assert/strict';
import { scrub } from './scrub.ts';

const shows = (input) => `input: ${JSON.stringify(input)}`;

// Phone numbers: one test per input. Surrounding whitespace is not checked.
for (const phone of [
	'+91 98765 43210',
	'9876543210',
	'098765-43210',
	'+1 (415) 555-0132',
	'(+91) 98765 43210',
	'+44 20 7946 0958',
	'415.555.0132',
	'+91\u00a098765\u201143210',
	'9876543210 9123456780',
	'+91 98765 43210 / +91 91234 56780'
]) {
	test(`phone: removes ${phone}`, () => {
		assert.equal(scrub(phone).replace('/', '').trim(), '', shows(phone));
	});
}

test('removes emails and links', () => {
	for (const input of [
		'a.b+jobs@example.co.in',
		'https://github.com/someone',
		'www.example.com/me',
		'linkedin.com/in/someone',
		'in.linkedin.com/in/someone',
		'GitHub.com/someone',
		'facebook.com/someone',
		'm.facebook.com/someone',
		'instagram.com/someone',
		't.me/someone'
	]) {
		assert.equal(scrub(input), '', shows(input));
	}
});

test('kept: dates, metrics, skills and non-profile domains', () => {
	for (const input of [
		'2021-2024',
		'2018 - 2020',
		'Jan 2021 – Mar 2024',
		'10,000,000 users',
		'85 2018-2022',
		'2019 2020 2021',
		'01-2018 - 03-2020',
		'2018-01-06',
		'2018-01 2020-03',
		'Acme 06-2018 08-2020',
		'Acme 06-2018-08-2020',
		'Acme 06-2018 -08-2020',
		'Acme 01-06-2018 31-08-2020 Go',
		'Acme 2018-06-01 2020-08-31',
		'192.168.100.200',
		'12345\n67890',
		'Node.js',
		'Node.js/Express',
		'Next.js/React',
		'ASP.NET/C#',
		'99.95% uptime',
		'GitLab.com migration',
		'notgithub.com/repo',
		'notfacebook.com/page',
		'about.me/page',
		'Instagram.com campaigns',
		'  Go    PostgreSQL\tDocker  '
	]) {
		assert.equal(scrub(input, 'Asha Rao'), input, shows(input));
	}
});

test('tidies only the whitespace around a removal', () => {
	for (const [input, want] of [
		['Email: a@b.com', 'Email:'],
		['Email:a@b.com Pune', 'Email: Pune'],
		['Pune a@b.com India', 'Pune India'],
		['Pune linkedin.com/in/x github.com/x India', 'Pune India'],
		['linkedin.com/in/x github.com/x India', 'India'],
		['2018-2022 9876543210', '2018-2022'],
		['Pune 411001 9876543210', 'Pune 411001'],
		['Python 3.11 9876543210', 'Python 3.11'],
		['Served 10,000 415-555-0132', 'Served 10,000'],
		['Pune, 9876543210, India', 'Pune, , India'],
		['https://asha.dev•Go•React', '•Go•React'],
		['  a@b.com | Pune    India', '  | Pune    India'],
		['Skills\n\nlinkedin.com/in/someone\r\n\nGo', 'Skills\n\n\r\n\nGo']
	]) {
		assert.equal(scrub(input), want, shows(input));
	}
});

test('removes the whole name only, ignoring case', () => {
	assert.equal(scrub('Asha Rao', 'Asha Rao'), '');
	assert.equal(scrub('ASHA   RAO, Engineer', 'Asha Rao'), ', Engineer');
	assert.equal(scrub('Ashar Rao and Asha Raoul', 'Asha Rao'), 'Ashar Rao and Asha Raoul');
	assert.equal(scrub('Ashar', 'Asha'), 'Ashar');
	assert.equal(scrub('Asha\nRao', 'Asha Rao'), 'Asha\nRao');
});

test('handles names in any script', () => {
	assert.equal(scrub('José Núñez, Pune', 'José Núñez'), ', Pune');
	assert.equal(scrub('José Núñez, Pune'.normalize('NFD'), 'José Núñez'), ', Pune');
	assert.equal(scrub('आशा राव Pune', 'आशा राव'), 'Pune');
	assert.equal(scrub('आशा रावत', 'आशा राव'), 'आशा रावत');
	assert.equal(scrub('Jean-Luc Picard', 'Jean-Luc'), 'Picard');
});

test('empty names and regex characters in names are safe', () => {
	assert.equal(scrub('Asha Rao', ''), 'Asha Rao');
	assert.equal(scrub('Asha Rao', '   '), 'Asha Rao');
	assert.equal(scrub('A. (Rao) Pune', 'A. (Rao)'), 'Pune');
	assert.equal(scrub('Ax (Rao)', 'A. (Rao)'), 'Ax (Rao)');
});

test('strips NUL characters and keeps line breaks', () => {
	assert.equal(scrub('a\u0000b'), 'ab');
	assert.equal(scrub('a@b\u0000.com'), '');
	const sections = 'Experience\n\nAcme\n\nEducation\n';
	assert.equal(scrub(sections), sections);
});
