// Quick entry previews a drive. Only a server-rendered replacement of the
// progress panel can move the white needle or change the recorded reading.
(function () {
	"use strict";

	const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
	const tenths = hours => Math.round(Number(hours) * 10);
	const hours = units => String(Math.round(units) / 10);
	const angle = fraction => "rotate(" + (141 + fraction * 258) + " 172 163)";
	let mode = "total";
	let panel;
	let saved;
	let editingTotals = false;
	let draft;

	function selectDial(name) {
		mode = name;
		for (const button of panel.querySelectorAll("[data-dial]")) {
			button.setAttribute("aria-pressed", String(button.dataset.dial === mode));
		}
		for (const dial of panel.querySelectorAll(".instrument")) {
			dial.hidden = dial.dataset.mode !== mode;
		}
	}

	function instrument(element, previous) {
		const name = element.dataset.mode;
		const goal = tenths(element.dataset.goal);
		const total = tenths(element.dataset.hours);
		const fraction = value => Math.min(value / goal, 1);
		const needle = element.querySelector(".needle");
		const sweep = element.querySelector(".sweep");
		const marks = element.querySelector(".marks").children;
		const reading = element.querySelector(".readout strong");
		const pending = element.querySelector(".pending");
		const label = element.querySelector(".gain");
		let readingFrame, previewFrame;
		let shown = total;
		let extra = 0;
		let lit = -1;

		function previewArc() {
			const start = fraction(shown);
			const end = fraction(shown + extra);
			pending.setAttribute("visibility", end > start ? "visible" : "hidden");
			pending.firstElementChild.setAttribute("stroke-dasharray", "0 " + start + " " + (end - start) + " 1");
			pending.lastElementChild.setAttribute("transform", angle(end));
		}

		function draw(value) {
			shown = value;
			const position = fraction(value);
			needle.setAttribute("transform", angle(position));
			sweep.setAttribute("stroke-dasharray", position + " 1");
			const last = Math.floor(position * (marks.length - 1) + 1e-7);
			if (lit !== last) {
				for (let i = 0; i < marks.length; i++) {
					marks[i].classList.toggle("lit", i <= last);
				}
				lit = last;
			}
			reading.textContent = hours(value);
			reading.classList.toggle("long-reading", reading.textContent.length > 4);
			previewArc();
		}

		// Start rapid successive saves at the last painted position.
		const from = previous ? previous.shown : total;
		const change = previous ? total - previous.total : 0;
		if (change) {
			label.textContent = (change > 0 ? "+" : "") + hours(change) + " h saved";
		}
		if (from === total || reducedMotion.matches) {
			draw(total);
		} else {
			const start = performance.now();
			function sweepToSaved(now) {
				const t = Math.min(1, Math.max(0, (now - start) / 850));
				draw(from + (total - from) * t * t * (3 - 2 * t));
				if (t < 1) readingFrame = requestAnimationFrame(sweepToSaved);
			}
			reading.classList.add("counting");
			sweepToSaved(start);
		}

		return {
			total,
			get shown() { return shown; },
			stop() {
				cancelAnimationFrame(readingFrame);
				cancelAnimationFrame(previewFrame);
			},
			preview(amount) {
				cancelAnimationFrame(previewFrame);
				label.textContent = amount ? "+" + hours(amount) + " h pending" : "";
				const start = performance.now();
				const origin = extra;
				function move(now) {
					const t = reducedMotion.matches ? 1 : Math.min(1, Math.max(0, (now - start) / 220));
					extra = amount + (origin - amount) * (1 - t) ** 3;
					previewArc();
					if (t < 1) previewFrame = requestAnimationFrame(move);
				}
				move(start);
			},
		};
	}

	function setup() {
		const next = document.getElementById("progress-panel");
		if (next === panel || !next) return;
		panel = next;
		const form = panel.querySelector("#drive-form");
		const editor = panel.querySelector("#progress-form");
		if (!form || !editor) return;

		const previous = saved;
		saved = {};
		for (const element of panel.querySelectorAll(".instrument")) {
			const key = element.dataset.mode;
			const old = previous && previous[key];
			if (old) old.stop();
			saved[key] = instrument(element, old);
		}
		if (previous && previous.night.total === saved.night.total && previous.total.total !== saved.total.total) {
			mode = "total";
		}
		selectDial(mode);
		for (const button of panel.querySelectorAll("[data-dial]")) {
			button.addEventListener("click", () => selectDial(button.dataset.dial));
		}
		const feedback = form.querySelector(".save-feedback");
		if (editingTotals && feedback) editor.append(feedback);

		const day = form.elements.add_day;
		const night = form.elements.add_night;
		const used = tenths(form.dataset.used);
		const cap = tenths(form.dataset.cap);
		const room = tenths(form.dataset.limit) - saved.total.total;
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

		function update(changed) {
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
				preview.textContent = "After saving · " + hours(saved.total.total + sum) +
					" h total, including " + hours(saved.night.total + tenths(night.value)) + " h at night";
			} else {
				preview.textContent = room < 5 ? "Use Edit current totals for corrections." :
					hours(cap - used) + " h of weekly credit left";
			}
			if (changed || sum) {
				saved.total.preview(sum);
				saved.night.preview(tenths(night.value));
			}
		}

		form.addEventListener("click", event => {
			const button = event.target.closest("[data-step]");
			if (!button || button.disabled) return;
			const input = button.closest(".step").querySelector("input");
			const delta = Number(button.dataset.step);
			if (tenths(input.value) + delta < 0 || (delta > 0 && tenths(day.value) + tenths(night.value) + delta > room)) return;
			input.value = hours(tenths(input.value) + delta);
			draft = { day: day.value, night: night.value };
			if (input === day) selectDial("total");
			if (feedback) feedback.remove();
			form.querySelector(".form-error").hidden = true;
			update(true);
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
		update(false);
	}
	setup();
	document.addEventListener("htmx:afterSwap", setup);
	document.documentElement.classList.add("has-instruments");
})();
