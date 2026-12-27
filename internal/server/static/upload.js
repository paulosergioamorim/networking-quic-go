// The upload queue. Each picked file is sent in its own POST /songs, one at a
// time, so that the size limit, the quota and the errors stay per file. The
// queue is in memory: it goes on across pages, but not across a reload.
(() => {
	const items = [];
	let sending = false;
	let source;

	// A folder brings everything in it, and accept does not apply to it.
	const inFolder = (form) => [...form.elements.folder.files];
	const isMP3 = (file) => file.name.toLowerCase().endsWith(".mp3");
	const picked = (form) => [...form.elements.files.files, ...inFolder(form).filter(isMP3)];

	const element = (tag, className = "", text = "") => {
		const node = document.createElement(tag);
		node.className = className;
		node.textContent = text;
		return node;
	};

	// A field of a row's correction form, and the label that names it.
	const field = (text, name, fileName, value = "") => {
		const label = element("label", "", text);
		const input = element("input");
		input.name = name;
		input.value = value;
		input.autocomplete = "off";
		label.append(element("span", "visually-hidden", ` de ${fileName}`), input);
		return label;
	};

	const count = (state) => items.filter((item) => item.state === state).length;

	// Brings the queue page up to date, if it is the one showing.
	const show = () => {
		const list = document.querySelector("#upload-queue");
		if (!list || items.length === 0) {
			return;
		}
		// The rows are kept, not rebuilt, so that the focus stays where it is.
		list.append(...items.map((item) => item.row).filter((row) => row.parentNode !== list));
		const pending = count("queued") + count("sending");
		document.querySelector("#upload-summary").textContent =
			`${count("done")} de ${items.length} enviados, ${pending} na fila, ${count("failed")} com falha.`;
		document.querySelector(".retry-all").hidden = count("failed") === 0;
	};

	const setState = (item, state, message) => {
		item.state = state;
		item.row.dataset.state = state;
		item.status.textContent = message;
		item.fix.hidden = state !== "failed";
		show();
	};

	const newItem = (file, fields) => {
		const name = file.webkitRelativePath || file.name;
		const row = element("li");
		row.tabIndex = -1;
		const status = element("p", "upload-state");
		const retry = element("button", "row-action", "Tentar de novo");
		retry.append(element("span", "visually-hidden", ` o envio de ${name}`));
		// The server may have refused the title or the artist, so they are sent
		// again as they read here.
		const fix = element("form", "upload-fix");
		fix.append(field("Título", "title", name, fields.title), field("Artista", "artist", name, fields.artist), retry);
		row.append(element("p", "upload-name", name), status, fix);
		const item = { file, fields, row, status, fix };
		items.push(item);
		setState(item, "queued", "Na fila");
		return item;
	};

	// The requests come from an element of their own, outside #content, so that
	// the queue goes on when the page changes. It is not the form, or htmx would
	// send every picked file along.
	const sender = () => {
		if (!source) {
			source = element("div");
			source.setAttribute("hx-encoding", "multipart/form-data");
			source.hidden = true;
			document.body.append(source);
		}
		return source;
	};

	const send = async (item) => {
		setState(item, "sending", "Enviando…");
		const answer = element("div");
		sender().append(answer);
		// A network error rejects. Sending a file again is safe: the server
		// recognizes audio it already has.
		await htmx.ajax("POST", "/songs", {
			source: sender(),
			target: answer,
			swap: "innerHTML",
			values: { ...item.fields, file: item.file },
		}).catch(() => {});
		// Error statuses other than 413 and 422 are not swapped in.
		const message = answer.querySelector("p")?.textContent;
		const refused = answer.querySelector(".form-error") !== null;
		answer.remove();
		setState(item, message && !refused ? "done" : "failed", message || "Falha no envio.");
	};

	const run = async () => {
		if (sending) {
			return;
		}
		sending = true;
		let item;
		while ((item = items.find((each) => each.state === "queued"))) {
			await send(item);
		}
		sending = false;
	};

	const requeue = (failed) => {
		for (const item of failed) {
			const { title, artist } = item.fix.elements;
			item.fields = { title: title.value, artist: artist.value };
			setState(item, "queued", "Na fila");
		}
		run();
	};

	document.addEventListener("click", (event) => {
		if (event.target.closest(".retry-all")) {
			requeue(items.filter((item) => item.state === "failed"));
			document.querySelector("#content").focus();
		}
	});

	htmx.onLoad(show);

	// Leaving or reloading drops the files still to be sent.
	window.addEventListener("beforeunload", (event) => {
		if (items.some((item) => item.state !== "done")) {
			event.preventDefault();
		}
	});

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

	document.addEventListener("submit", (event) => {
		const form = event.target;
		if (form.matches(".upload-fix")) {
			event.preventDefault();
			const item = items.find((each) => each.fix === form);
			// The form is about to be hidden, and would take the focus along.
			item.row.focus();
			requeue([item]);
			return;
		}
		if (!form.matches(".upload")) {
			return;
		}
		event.preventDefault();
		const result = form.querySelector("#upload-result");
		const files = picked(form);
		if (files.length === 0) {
			result.replaceChildren(element("p", "", "Escolha um arquivo MP3 ou uma pasta com MP3."));
			return;
		}
		const fields = {};
		if (files.length === 1 && !form.elements.title.disabled) {
			fields.title = form.elements.title.value;
			fields.artist = form.elements.artist.value;
		}
		const ignored = inFolder(form).filter((file) => !isMP3(file)).length;
		for (const file of files) {
			newItem(file, fields);
		}
		result.replaceChildren(element("p", "",
			`${files.length === 1 ? "1 arquivo" : `${files.length} arquivos`} na fila. Acompanhe em Envios.` +
			(ignored > 0 ? ` Ignorados por não serem MP3: ${ignored}.` : "")));
		form.reset();
		run();
	});

	// What the last upload answered is old news once its dialog is closed. close
	// does not bubble, hence the capture phase.
	document.addEventListener("close", (event) => {
		event.target.querySelector?.("#upload-result")?.replaceChildren();
	}, true);
})();
