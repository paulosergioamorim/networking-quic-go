// Makes the tracks of a playlist draggable, again after each htmx swap.
htmx.onLoad((root) => {
	for (const list of root.querySelectorAll("tbody[data-playlist]")) {
		Sortable.create(list, {
			handle: ".drag-handle",
			draggable: "tr:not(.more)",
			animation: 150,
			onEnd: ({ oldIndex, newIndex }) => {
				if (oldIndex === newIndex) {
					return;
				}
				htmx.ajax("POST", `/playlists/${list.dataset.playlist}/tracks/${oldIndex}/move`, {
					values: { to: newIndex },
					target: "#content",
					select: "#content",
					swap: "outerHTML",
				});
			},
		});
	}
});

// A change answers with the whole page, which has to hold the tracks loaded so
// far, not only the first ones.
document.addEventListener("htmx:configRequest", (event) => {
	const list = document.querySelector("tbody[data-playlist]");
	if (list && event.detail.verb !== "get" && event.detail.path.startsWith("/playlists/")) {
		event.detail.parameters.shown = list.querySelectorAll("tr:not(.more)").length;
	}
});

// Sortable has already moved the row when the server refuses, so only a reload
// shows what is really stored.
for (const failure of ["htmx:responseError", "htmx:sendError"]) {
	document.addEventListener(failure, (event) => {
		if (event.detail.pathInfo.requestPath.endsWith("/move")) {
			location.reload();
		}
	});
}

// The swap removes the button that was pressed, so the focus follows the track to
// its new row. By position, because a song may be in a playlist twice.
document.addEventListener("htmx:afterSettle", (event) => {
	const pressed = event.detail.requestConfig?.elt;
	if (!pressed?.dataset.move) {
		return;
	}
	const row = document.querySelectorAll("tbody[data-playlist] tr")[event.detail.requestConfig.parameters.to];
	// The first and last rows have one of the two buttons disabled.
	(row.querySelector(`[data-move="${pressed.dataset.move}"]:enabled`) ?? row.querySelector("[data-move]:enabled")).focus();
});

// The removed row takes its button along, so the focus goes to the track that
// took its place, or to the one before, or to the heading of an emptied list.
document.addEventListener("htmx:afterSettle", (event) => {
	const position = event.detail.requestConfig?.elt.dataset.remove;
	if (position === undefined) {
		return;
	}
	const buttons = document.querySelectorAll("[data-remove]");
	const next = buttons[Math.min(position, buttons.length - 1)] ?? document.querySelector("#content h1 input");
	next.focus();
});

// Enter leaves the title to save it, and the answer brings a new field. A focus
// that moved to something outside #content is left where it is.
document.addEventListener("htmx:afterSettle", (event) => {
	if (event.detail.requestConfig?.elt.matches(".title-input") && document.activeElement === document.body) {
		document.querySelector("#content h1 input").focus();
	}
});

// A refused name comes back as a whole page, with the dialog closed over the error.
htmx.onLoad((root) => {
	root.querySelector("dialog:has(.form-error)")?.showModal();
});

// Creating a playlist swaps out the dialog along with the field that had the
// focus, so it goes back to the button that opens it.
document.addEventListener("htmx:afterSettle", (event) => {
	if (event.detail.requestConfig?.elt.matches(".new-playlist") && !document.querySelector("dialog[open]")) {
		document.querySelector("[command=show-modal]").focus();
	}
});

// The popup of a song closes by itself once the answer has had time to be read,
// and forgets it, so that it opens clean the next time.
(() => {
	const timers = new WeakMap();

	document.addEventListener("htmx:afterSwap", (event) => {
		const menu = event.detail.target.closest(".add-menu");
		if (menu?.matches(":popover-open")) {
			clearTimeout(timers.get(menu));
			timers.set(menu, setTimeout(() => menu.hidePopover(), 2000));
		}
	});

	// toggle does not bubble, hence the capture phase.
	document.addEventListener("toggle", (event) => {
		if (event.target.matches(".add-menu") && event.newState === "closed") {
			clearTimeout(timers.get(event.target));
			event.target.querySelector("output").textContent = "";
		}
	}, true);
})();
