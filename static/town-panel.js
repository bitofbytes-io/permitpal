// Quick entry works independently of WebGL. All saved values and available
// weekly credit come from the server-rendered form.
(function () {
	"use strict";

	function minutes(value) {
		const [h, m] = value.split(":");
		return m === undefined ? Math.round(Number(h) * 60) : Number(h) * 60 + Number(m);
	}

	function duration(value) {
		const h = Math.floor(value / 60);
		const m = value % 60;
		if (!m) return h + " h";
		return (h ? h + " h " : "") + m + " min";
	}
	let panel;
	let saved;
	let editingTotals = false;
	let draft;

	function setup() {
		const next = document.getElementById("progress-panel");
		if (next === panel || !next) return;
		panel = next;
		const form = panel.querySelector("#drive-form");
		const editor = panel.querySelector("#progress-form");
		if (!form || !editor) return;

		const previous = saved;
		saved = {
			total: minutes(form.elements.base_total.value),
			night: minutes(form.elements.base_night.value),
		};
		const feedback = form.querySelector(".save-feedback");
		if (editingTotals && feedback) editor.append(feedback);

		const day = form.elements.add_day;
		const night = form.elements.add_night;
		const used = minutes(form.dataset.used);
		const cap = minutes(form.dataset.cap);
		const room = minutes(form.dataset.limit) - saved.total;
		const submit = form.querySelector("button[type=submit]");
		const preview = form.querySelector(".preview");
		const steps = form.querySelectorAll(".step");
		const ticks = form.querySelectorAll(".ticks i");
		// Carry explicit edits across a full-editor swap. A successful
		// quick add consumes the draft. The initial shortcut is not an edit.
		if (!editingTotals) draft = undefined;
		if (draft) {
			day.value = draft.day;
			night.value = draft.night;
		} else if (!previous && room >= 60) {
			day.value = "1";
		}

		function update() {
			const sum = minutes(day.value) + minutes(night.value);
			for (const step of steps) {
				const input = step.querySelector("input");
				const value = minutes(input.value);
				input.dataset.minutes = value;
				const button = step.querySelector(".time-value");
				button.firstElementChild.textContent = value >= 60 && value % 60 ?
					Math.floor(value / 60) + "h " + value % 60 + "m" : duration(value);
				button.setAttribute("aria-label", "Edit " + button.dataset.period + " time, " + duration(value));
				step.firstElementChild.disabled = value === 0;
				step.lastElementChild.disabled = sum + 30 > room;
			}
			submit.disabled = sum === 0 || sum > room;
			submit.firstElementChild.textContent = sum ? "Add " + (sum % 60 ? duration(sum) :
				sum / 60 + (sum === 60 ? " hour" : " hours")) : "Add hours";
			ticks.forEach((tick, i) => {
				const fill = value => Math.max(0, Math.min(60, value - i * 60)) / 60 * 100 + "%";
				tick.style.setProperty("--used", fill(used));
				tick.style.setProperty("--pending", fill(used + sum));
			});
			if (sum > room) {
				preview.textContent = "Reduce this drive to stay within " + form.dataset.limit + " total hours.";
			} else if (sum + used > cap) {
				preview.textContent = "Only " + duration(cap - used) + " more can count this week.";
			} else if (sum) {
				preview.textContent = "After saving · " + duration(saved.total + sum) +
					" total, including " + duration(saved.night + minutes(night.value)) + " at night";
			} else {
				preview.textContent = room === 0 ? "Use Edit current totals for corrections." :
					duration(cap - used) + " of weekly credit left";
			}
			document.dispatchEvent(new CustomEvent("permitpal:draft", {
				detail: { day: minutes(day.value), night: minutes(night.value) },
			}));
		}

		function setDuration(input, value) {
			input.value = Math.floor(value / 60) + ":" + String(value % 60).padStart(2, "0");
			draft = { day: day.value, night: night.value };
			if (feedback) feedback.remove();
			form.querySelector(".form-error").hidden = true;
			update();
			// The shared queue must cancel this save if its draft changed.
			input.dispatchEvent(new Event("input", { bubbles: true }));
		}

		const dialog = panel.querySelector("#drive-time");
		const fields = dialog.querySelector("form");
		const { hours: h, minutes: m } = fields.elements;
		const error = dialog.querySelector(".duration-error");
		let editing;
		function clearError() {
			error.hidden = true;
			h.removeAttribute("aria-invalid");
			m.removeAttribute("aria-invalid");
		}
		function invalid(field, message) {
			error.textContent = message;
			error.hidden = false;
			field.setAttribute("aria-invalid", "true");
			field.focus();
			field.select();
		}
		form.addEventListener("click", event => {
			const button = event.target.closest(".step button");
			if (!button || button.disabled) return;
			const input = button.closest(".step").querySelector("input");
			const value = minutes(input.value);
			if (button.hasAttribute("data-step")) {
				setDuration(input, Math.max(0, value + Number(button.dataset.step)));
				return;
			}
			editing = input;
			clearError();
			dialog.querySelector("h2").textContent = button.dataset.period + " driving time";
			h.value = Math.floor(value / 60);
			m.value = value % 60;
			dialog.showModal();
			h.select();
		});
		fields.addEventListener("input", clearError);
		fields.addEventListener("focusin", event => {
			if (event.target instanceof HTMLInputElement) event.target.select();
		});
		dialog.querySelector("button[type=button]").addEventListener("click", () => dialog.close());
		fields.addEventListener("submit", event => {
			event.preventDefault();
			if (!h.value && !m.value) return invalid(h, "Enter hours or minutes.");
			if (!h.validity.valid || Number(h.value) > Number(form.dataset.limit)) return invalid(h, "Enter whole hours from 0 to 1000.");
			if (!m.validity.valid) return invalid(m, "Enter minutes from 0 to 59.");
			const value = Number(h.value) * 60 + Number(m.value);
			const other = minutes(editing === day ? night.value : day.value);
			if (value > Math.max(0, room - other)) {
				return invalid(h, "This drive would exceed " + form.dataset.limit + " recorded hours.");
			}
			setDuration(editing, value);
			dialog.close();
		});
		form.addEventListener("submit", event => {
			// A quick save would replace any unsubmitted edits below.
			if (Array.from(editor.elements).some(field => field.tagName === "INPUT" && field.value !== field.defaultValue)) {
				event.preventDefault();
				event.stopImmediatePropagation();
				const error = form.querySelector(".form-error");
				error.textContent = "Save your edits to totals and dates first.";
				error.hidden = false;
			}
		}, true);
		form.addEventListener("htmx:beforeRequest", () => { editingTotals = false; });
		editor.addEventListener("htmx:beforeRequest", () => { editingTotals = true; });
		update();
	}
	setup();
	document.addEventListener("htmx:afterSwap", setup);
	document.documentElement.classList.add("has-instruments");
})();

// A manual choice persists. A confirmed drive only sets this visit's sky.
(function () {
	const sky = document.getElementById("sky");
	if (!sky) return;
	const root = document.documentElement;
	const scheme = matchMedia("(prefers-color-scheme: dark)");
	let preference;
	try {
		preference = localStorage.getItem("permitpal:sky");
	} catch { /* Storage is optional. */ }

	function setSky(value) {
		root.dataset.sky = value;
		sky.querySelector("span").textContent = value === "night" ? "Make it day" : "Make it night";
		sky.hidden = false;
		document.dispatchEvent(new Event("permitpal:sky"));
	}
	function systemSky() {
		setSky(scheme.matches ? "night" : "day");
	}
	if (preference === "night" || preference === "day") setSky(preference);
	else {
		systemSky();
		scheme.addEventListener("change", systemSky);
	}
	function override(value) {
		root.classList.add("sky-change");
		scheme.removeEventListener("change", systemSky);
		setSky(value);
	}
	sky.addEventListener("click", () => {
		override(root.dataset.sky === "night" ? "day" : "night");
		try {
			localStorage.setItem("permitpal:sky", root.dataset.sky);
		} catch { /* Keep the choice for this visit. */ }
	});
	document.addEventListener("htmx:beforeRequest", event => {
		const form = event.detail.elt;
		if (form.id !== "drive-form") return;
		const day = Number(form.elements.add_day.dataset.minutes);
		const night = Number(form.elements.add_night.dataset.minutes);
		if (day === night) return;
		form.addEventListener("htmx:afterRequest", response => {
			if (response.detail.successful) override(night > day ? "night" : "day");
		}, { once: true });
	});
})();
