// The sidebar stays put while #content is swapped, so it has to be told which
// page is showing.
for (const moved of ["htmx:pushedIntoHistory", "htmx:replacedInHistory", "htmx:historyRestore"]) {
	document.addEventListener(moved, () => {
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

// Following a link swaps #content without loading a page, so the focus is moved to
// the new heading for a screen reader to announce it. Forms keep theirs.
document.addEventListener("htmx:afterSettle", (event) => {
	if (!event.detail.boosted || !event.detail.requestConfig.elt.matches("a")) {
		return;
	}
	const heading = document.querySelector("#content h1");
	heading.tabIndex = -1;
	heading.focus();
});
