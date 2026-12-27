// The sidebar stays put while #content is swapped, so it has to be told which
// page is showing.
for (const moved of ["htmx:pushedIntoHistory", "htmx:replacedInHistory", "htmx:historyRestore"]) {
	document.addEventListener(moved, () => {
		// On narrow screens the links are in a popover, which would stay open.
		document.querySelector("#menu:popover-open")?.hidePopover();
		const links = [...document.querySelectorAll(".nav a")];
		// A page under a section, like /playlists/3, belongs to it.
		const section = links
			.map((link) => link.getAttribute("href"))
			.find((href) => href !== "/" && `${location.pathname}/`.startsWith(`${href}/`)) ?? "/";
		for (const link of links) {
			if (link.getAttribute("href") === section) {
				link.setAttribute("aria-current", "page");
			} else {
				link.removeAttribute("aria-current");
			}
		}
	});
}

// Back fetches the page without reading HX-Redirect, and follows the redirect of
// an expired session by itself.
document.addEventListener("htmx:historyCacheMissLoad", (event) => {
	if (new URL(event.detail.xhr.responseURL).pathname === "/login") {
		location.assign("/login");
	}
});

// htmx drops error responses. A 422 or a 413 carries HTML saying what was wrong,
// to be shown like any other answer.
document.addEventListener("htmx:beforeSwap", (event) => {
	if ([413, 422].includes(event.detail.xhr.status)) {
		event.detail.shouldSwap = true;
		event.detail.isError = false;
	}
});

// Content swapped in without loading a page is only announced if the focus moves
// to it.
const focusHeading = () => {
	const heading = document.querySelector("#content h1");
	heading.tabIndex = -1;
	heading.focus();
};

// Following a link or deleting a playlist leads to another page. Forms keep their
// focus.
document.addEventListener("htmx:afterSettle", (event) => {
	const source = event.detail.requestConfig?.elt;
	if (source?.matches(".delete-playlist") || (event.detail.boosted && source.matches("a"))) {
		focusHeading();
	}
});

// So does going back or forward.
document.addEventListener("htmx:historyRestore", focusHeading);

// The removed row takes its button along, so the focus goes to the one that took
// its place, or to the one before, or to the heading when none is left.
document.addEventListener("htmx:beforeRequest", (event) => {
	const button = event.detail.elt;
	if (!button.matches("[data-delete-song]")) {
		return;
	}
	const position = [...document.querySelectorAll("[data-delete-song]")].indexOf(button);
	// Watched in the list itself: htmx has no event after deleting a target.
	const observer = new MutationObserver(() => {
		if (button.isConnected) {
			return;
		}
		observer.disconnect();
		const buttons = document.querySelectorAll("[data-delete-song]");
		const next = buttons[Math.min(position, buttons.length - 1)];
		if (next) {
			next.focus();
		} else {
			focusHeading();
		}
	});
	observer.observe(button.closest("tbody"), { childList: true });
});
