// Quick entry works independently of WebGL. All saved values and available
// weekly credit come from the server-rendered form.
(function () {
	"use strict";

	const tenths = hours => Math.round(Number(hours) * 10);
	const hours = units => String(Math.round(units) / 10);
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
			total: tenths(form.elements.base_total.value),
			night: tenths(form.elements.base_night.value),
		};
		const feedback = form.querySelector(".save-feedback");
		if (editingTotals && feedback) editor.append(feedback);

		const day = form.elements.add_day;
		const night = form.elements.add_night;
		const used = tenths(form.dataset.used);
		const cap = tenths(form.dataset.cap);
		const room = tenths(form.dataset.limit) - saved.total;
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
		} else if (!previous && room >= 10) {
			day.value = "1";
		}

		function update() {
			const sum = tenths(day.value) + tenths(night.value);
			for (const step of steps) {
				const value = tenths(step.querySelector("input").value);
				step.querySelector("b").textContent = hours(value) + " h";
				step.firstElementChild.disabled = value === 0;
				step.lastElementChild.disabled = sum + 5 > room;
			}
			submit.disabled = sum === 0 || sum > room;
			submit.firstElementChild.textContent = sum ? "Add " + hours(sum) + (sum === 10 ? " hour" : " hours") : "Add hours";
			ticks.forEach((tick, i) => {
				const fill = value => Math.max(0, Math.min(10, value - i * 10)) * 10 + "%";
				tick.style.setProperty("--used", fill(used));
				tick.style.setProperty("--pending", fill(used + sum));
			});
			if (sum > room) {
				preview.textContent = "Reduce this drive to stay within " + form.dataset.limit + " total hours.";
			} else if (sum + used > cap) {
				preview.textContent = "Only " + hours(cap - used) + " more hours can count this week.";
			} else if (sum) {
				preview.textContent = "After saving · " + hours(saved.total + sum) +
					" h total, including " + hours(saved.night + tenths(night.value)) + " h at night";
			} else {
				preview.textContent = room < 5 ? "Use Edit current totals for corrections." :
					hours(cap - used) + " h of weekly credit left";
			}
			document.dispatchEvent(new CustomEvent("permitpal:draft", {
				detail: { day: tenths(day.value), night: tenths(night.value) },
			}));
		}

		form.addEventListener("click", event => {
			const button = event.target.closest("[data-step]");
			if (!button || button.disabled) return;
			const input = button.closest(".step").querySelector("input");
			const delta = Number(button.dataset.step);
			if (tenths(input.value) + delta < 0 || (delta > 0 && tenths(day.value) + tenths(night.value) + delta > room)) return;
			input.value = hours(tenths(input.value) + delta);
			draft = { day: day.value, night: night.value };
			if (feedback) feedback.remove();
			form.querySelector(".form-error").hidden = true;
			update();
			// The shared queue must cancel this save if its draft changed.
			input.dispatchEvent(new Event("input", { bubbles: true }));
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
		const day = Number(form.elements.add_day.value);
		const night = Number(form.elements.add_night.value);
		if (day === night) return;
		form.addEventListener("htmx:afterRequest", response => {
			if (response.detail.successful) override(night > day ? "night" : "day");
		}, { once: true });
	});
})();
