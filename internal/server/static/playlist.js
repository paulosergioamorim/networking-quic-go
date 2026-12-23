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
