// Asks the question of hx-confirm in the page's own dialog, instead of the
// confirm() of the browser.
document.addEventListener("htmx:confirm", (event) => {
	// htmx fires it for every request, with or without a question.
	if (!event.detail.question) {
		return;
	}
	event.preventDefault();
	const dialog = document.querySelector("#confirm");
	dialog.querySelector("#confirm-question").textContent = event.detail.question;
	dialog.querySelector('[value="ok"]').textContent = event.detail.elt.textContent.trim();
	// Closing with Escape would otherwise keep the previous answer.
	dialog.returnValue = "";
	dialog.addEventListener("close", () => {
		if (dialog.returnValue === "ok") {
			event.detail.issueRequest(true);
		}
	}, { once: true });
	dialog.showModal();
});
