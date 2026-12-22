// Makes the tracks of a playlist draggable, again after each htmx swap.
htmx.onLoad((root) => {
	for (const list of root.querySelectorAll("tbody[data-playlist]")) {
		Sortable.create(list, {
			handle: ".drag-handle",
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

// htmx drops error responses; a 422 is the page again, with what was wrong.
document.addEventListener("htmx:beforeSwap", (event) => {
	if (event.detail.xhr.status === 422) {
		event.detail.shouldSwap = true;
		event.detail.isError = false;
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
