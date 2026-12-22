// The sidebar stays put while #content is swapped, so it has to be told which
// page is showing.
for (const moved of ["htmx:pushedIntoHistory", "htmx:replacedInHistory", "htmx:historyRestore"]) {
	document.addEventListener(moved, () => {
		const section = location.pathname.startsWith("/playlists") ? "/playlists" : "/";
		for (const link of document.querySelectorAll(".nav a")) {
			if (link.getAttribute("href") === section) {
				link.setAttribute("aria-current", "page");
			} else {
				link.removeAttribute("aria-current");
			}
		}
	});
}
