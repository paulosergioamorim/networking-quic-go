// Fields that look like text until edited. Enter saves by leaving the field, and
// Escape puts the stored value back.
document.addEventListener("keydown", (event) => {
	const field = event.target;
	if (!field.matches(".inline-edit") || (event.key !== "Enter" && event.key !== "Escape")) {
		return;
	}
	if (event.key === "Escape") {
		field.value = field.defaultValue;
	}
	field.blur();
});

// A PATCH leaves the field in place, so it has to learn what was stored. Only a
// 204 means saved: an expired session redirects to a login page that answers 200.
document.addEventListener("htmx:afterRequest", (event) => {
	const field = event.detail.elt;
	if (!field.matches(".inline-edit[hx-patch]")) {
		return;
	}
	if (event.detail.xhr.status === 204) {
		field.defaultValue = field.value.trim();
	}
	field.value = field.defaultValue;
});
