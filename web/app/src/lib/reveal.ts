/**
 * For {@attach} on an error, which may appear behind the bar or below the end of the side column.
 * A late one leaves the visitor alone who has scrolled past the button, which is right before the
 * error, or whose focus is elsewhere. In Safari a clicked button has no focus, so nothing has it.
 */
export function reveal(error: Element) {
	const { top, bottom } = (error.previousElementSibling ?? error).getBoundingClientRect();
	const focused = document.activeElement;
	const here = focused === document.body || focused?.closest('.job-actions');
	if (here && bottom > 0 && top < innerHeight) error.scrollIntoView({ block: 'nearest' });
}
