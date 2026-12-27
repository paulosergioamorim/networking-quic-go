// Sends each picked file in its own POST /songs, one at a time, so that the size
// limit, the quota and the errors stay per file.
(() => {
	// A folder brings everything in it, and accept does not apply to it.
	const inFolder = (form) => [...form.elements.folder.files];
	const isMP3 = (file) => file.name.toLowerCase().endsWith(".mp3");
	const picked = (form) => [...form.elements.files.files, ...inFolder(form).filter(isMP3)];

	const paragraph = (text, className = "") => {
		const p = document.createElement("p");
		p.textContent = text;
		p.className = className;
		return p;
	};

	// The requests come from an element of their own, outside #content, so that
	// the batch goes on when the page changes. It is not the form, or htmx would
	// send every picked file along.
	const sender = () => {
		const element = document.createElement("div");
		element.setAttribute("hx-encoding", "multipart/form-data");
		element.hidden = true;
		document.body.append(element);
		return element;
	};

	// A title or an artist describes one song, so they are off for a batch.
	const toggleFields = (form) => {
		const batch = inFolder(form).length > 0 || form.elements.files.files.length > 1;
		form.elements.title.disabled = batch;
		form.elements.artist.disabled = batch;
	};

	document.addEventListener("change", (event) => {
		if (event.target.matches(".upload input[type=file]")) {
			toggleFields(event.target.form);
		}
	});

	// reset fires before the values are cleared.
	document.addEventListener("reset", (event) => {
		if (event.target.matches(".upload")) {
			setTimeout(() => toggleFields(event.target));
		}
	});

	document.addEventListener("submit", async (event) => {
		const form = event.target;
		if (!form.matches(".upload")) {
			return;
		}
		event.preventDefault();
		const result = form.querySelector("#upload-result");
		const files = picked(form);
		if (files.length === 0) {
			result.replaceChildren(paragraph("Escolha um arquivo MP3 ou uma pasta com MP3."));
			return;
		}
		const fields = {};
		if (files.length === 1 && !form.elements.title.disabled) {
			fields.title = form.elements.title.value;
			fields.artist = form.elements.artist.value;
		}
		const ignored = inFolder(form).filter((file) => !isMP3(file)).length;
		const progress = paragraph("");
		result.replaceChildren(progress);
		const button = form.querySelector("button");
		button.disabled = true;

		const source = sender();

		let failed = 0;
		for (const [i, file] of files.entries()) {
			progress.textContent = `Enviando ${i + 1} de ${files.length}…`;
			const answer = document.createElement("div");
			result.append(paragraph(file.webkitRelativePath || file.name, "upload-name"), answer);
			// A network error rejects.
			await htmx.ajax("POST", "/songs", {
				source,
				target: answer,
				swap: "innerHTML",
				values: { ...fields, file },
			}).catch(() => {});
			// Error statuses other than 413 and 422 are not swapped in.
			if (!answer.hasChildNodes()) {
				answer.append(paragraph("Falha no envio."));
				failed++;
			} else if (answer.querySelector(".form-error")) {
				failed++;
			}
		}

		source.remove();
		progress.textContent = `${files.length - failed} de ${files.length} enviados.` +
			(ignored > 0 ? ` Ignorados por não serem MP3: ${ignored}.` : "");
		button.disabled = false;
		if (failed === 0) {
			form.reset();
		}
	});

	// What the last upload answered is old news once its dialog is closed, unless
	// it is still going. close does not bubble, hence the capture phase.
	document.addEventListener("close", (event) => {
		const form = event.target.querySelector?.(".upload");
		if (form && !form.querySelector("button:disabled")) {
			form.querySelector("#upload-result").replaceChildren();
		}
	}, true);
})();
