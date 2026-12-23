// The controls of the play bar. Every song arrives in a new <audio id="player">,
// so the listeners sit on the document, in the capture phase because media
// events do not bubble.
(() => {
	const volume = { level: 1, muted: false };

	const clock = (seconds) => {
		const whole = Number.isFinite(seconds) ? Math.floor(seconds) : 0;
		return `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, "0")}`;
	};

	// fill colors the part of a slider behind its thumb.
	const fill = (slider) => {
		const share = slider.max > 0 ? slider.value / slider.max : 0;
		slider.style.setProperty("--fill", `${share * 100}%`);
	};

	const sync = () => {
		const bar = document.querySelector(".playbar");
		const audio = document.querySelector("#player");
		if (!bar || !audio) {
			return;
		}
		const loaded = Number.isFinite(audio.duration);
		const toggle = bar.querySelector(".toggle");
		toggle.disabled = !audio.getAttribute("src");
		toggle.setAttribute("aria-label", audio.paused ? "Tocar" : "Pausar");
		bar.classList.toggle("is-playing", !audio.paused);
		// Only a song with another after it asks for that one when it ends.
		bar.querySelector(".next").disabled = !audio.hasAttribute("hx-get");

		const seek = bar.querySelector(".seek");
		seek.disabled = !loaded;
		seek.max = loaded ? audio.duration : 0;
		seek.value = audio.currentTime;
		seek.setAttribute("aria-valuetext", `${clock(audio.currentTime)} de ${clock(audio.duration)}`);
		fill(seek);
		bar.querySelector(".elapsed").textContent = clock(audio.currentTime);
		bar.querySelector(".total").textContent = clock(audio.duration);

		const level = bar.querySelector(".volume-level");
		level.value = audio.muted ? 0 : audio.volume;
		fill(level);
		const mute = bar.querySelector(".mute");
		mute.setAttribute("aria-pressed", audio.muted);
		bar.classList.toggle("is-muted", audio.muted || audio.volume === 0);
	};

	document.addEventListener("loadstart", (event) => {
		if (event.target.id === "player") {
			event.target.volume = volume.level;
			event.target.muted = volume.muted;
			sync();
		}
	}, true);
	for (const type of ["durationchange", "timeupdate", "play", "pause", "ended", "emptied", "volumechange"]) {
		document.addEventListener(type, (event) => {
			if (event.target.id === "player") {
				sync();
			}
		}, true);
	}

	document.addEventListener("click", (event) => {
		const audio = document.querySelector("#player");
		if (event.target.closest(".toggle")) {
			if (audio.paused) {
				audio.play();
			} else {
				audio.pause();
			}
		} else if (event.target.closest(".next")) {
			// Skipping is ending early, as far as htmx is concerned.
			htmx.trigger(audio, "ended");
		} else if (event.target.closest(".mute")) {
			volume.muted = audio.muted = !audio.muted;
		}
	});

	document.addEventListener("input", (event) => {
		const audio = document.querySelector("#player");
		if (event.target.matches(".seek")) {
			audio.currentTime = event.target.value;
		} else if (event.target.matches(".volume-level")) {
			volume.level = audio.volume = Number(event.target.value);
			volume.muted = audio.muted = false;
		}
	});
})();
