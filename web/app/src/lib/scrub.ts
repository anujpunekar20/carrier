// Runs in the browser, before the user reviews the text and before anything is uploaded.
// Skills, dates and metrics must survive: the same text is used to match jobs.

// Whitespace that is not a line break: removals never join lines.
const GAP = '[^\\S\\r\\n]';

// Links written without http or www are only recognised on these hosts, so that
// skills such as "Node.js/Express" are not mistaken for links.
const PROFILE_HOSTS = [
	'linkedin\\.com',
	'github\\.com',
	'gitlab\\.com',
	'bitbucket\\.org',
	'leetcode\\.com',
	'hackerrank\\.com',
	'kaggle\\.com',
	'stackoverflow\\.com',
	'medium\\.com',
	'twitter\\.com',
	'x\\.com',
	'behance\\.net',
	'dribbble\\.com',
	'facebook\\.com',
	'instagram\\.com',
	't\\.me'
].join('|');

const PATH = '[^\\s<>"()|,;•·[\\]]+';
const LINK = `\\b(?:https?://|www\\.)${PATH}`;
// The lookbehinds and bounded repeats keep matching linear on megabytes of text.
const PROFILE_LINK = `(?<![\\p{L}\\p{N}_.@-])(?:[a-z0-9-]{1,63}\\.){0,3}(?:${PROFILE_HOSTS})/${PATH}`;
const EMAIL =
	'(?<![\\p{L}\\p{N}_.%+-])[\\p{L}\\p{N}_.%+-]{1,64}@(?:[\\p{L}\\p{N}-]{1,63}\\.){1,8}\\p{L}{2,24}';

// 10 to 15 digits, with at most two separators between digits: "+1 (415) 555-0132".
// A spaced hyphen is three, so "+91 98765 - 43210" is kept, for the user to delete.
// Large plain numbers such as "1000000000" look the same as phones and are removed.
const HYPHEN = '[\\u2010\\u2011-]';
const SEPARATOR = `(?:${GAP}|[()]|${HYPHEN})`;
// Never run through a date: two years in a row, "2018-06" (with or without a day) or "06-2018".
const YEAR = '(?:19|20)\\d{2}(?!\\d)';
const MONTH_YEAR = `(?:0?[1-9]|1[0-2])${HYPHEN}${YEAR}(?!${HYPHEN}\\d{4})`;
const DATE = `(?<!\\d)(?:${YEAR}(?:${SEPARATOR}{1,3}${YEAR}|${HYPHEN}\\d{2}(?!\\d))|${MONTH_YEAR})`;
const DIGIT = `(?!${DATE})\\d`;
// Never start inside "3.11" or "10,000", or on a year.
const PHONE_START = `(?<!\\d)(?<!(?<![\\d+])\\d{1,3}[.,])[(+]{0,2}(?!${YEAR})`;
const DOTTED_PHONE = '(?<!\\d)(?:\\+?\\d{1,3}\\.)?\\d{3}\\.\\d{3}\\.\\d{4}';
const PHONE = `(?:${PHONE_START}${DIGIT}(?:${SEPARATOR}{0,2}${DIGIT}){9,14}?|${DOTTED_PHONE})(?!\\d)`;

// Removes every match of token (which must have no capture groups), along with
// the whitespace that the removal would otherwise leave doubled or dangling.
function remove(text: string, token: string): string {
	return text.replace(
		new RegExp(`(${GAP}{0,8})(?:${token})(${GAP}*)`, 'giu'),
		(match: string, before: string, after: string, offset: number) => {
			const next = text[offset + match.length];
			if (next === undefined || next === '\r' || next === '\n') return '';
			// Whitespace before an empty `before` means a line start or an earlier removal.
			const prev = text[offset - 1];
			return before || (prev === undefined || /\s/.test(prev) ? '' : after);
		}
	);
}

function removeName(text: string, name: string): string {
	const words = name.normalize('NFC').trim().split(/\s+/);
	if (words[0] === '') return text;
	const pattern = words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join(`${GAP}+`);
	// \b only knows ASCII letters, so spell out the word boundary for any script.
	const wordChar = '[\\p{L}\\p{M}\\p{N}_]';
	return remove(text, `(?<!${wordChar})${pattern}(?!${wordChar})`);
}

export function scrub(text: string, name = ''): string {
	// Links go before emails so that "https://user@host/path" is removed whole.
	// PDF text may hold decomposed accents, which would not match the account name.
	let out = text.normalize('NFC').replaceAll('\u0000', '');
	out = remove(out, LINK);
	out = remove(out, PROFILE_LINK);
	out = remove(out, EMAIL);
	out = remove(out, PHONE);
	return removeName(out, name);
}
