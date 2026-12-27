// Saves share the readiness card, so apply one response at a time.
// hx-sync drops repeated saves on the active form. Other forms stay editable.
(function () {
	var forms = "#progress-form, #drive-form, .checklist-row";
	var active = null;
	var waiting = new Map();

	function saveForm(elt) {
		return elt && elt.closest ? elt.closest(forms) : null;
	}

	function releaseNext() {
		// A detached or invalid form can fail to start. Keep draining until
		// beforeRequest marks a request in flight or the queue is empty.
		while (!active && waiting.size > 0) {
			var [form, issue] = waiting.entries().next().value;
			waiting.delete(form);
			if (form.isConnected) {
				issue(true);
			}
		}
	}

	function showError(form, message) {
		var error = form.querySelector(".form-error");
		error.textContent = message;
		error.hidden = false;
	}

	// htmx reads the fields when issueRequest runs. An edit cancels the
	// queued action so it can never submit a draft the driver hasn't saved.
	function cancelEditedSave(event) {
		var form = saveForm(event.target);
		if (waiting.delete(form)) {
			showError(form, "Changed since you clicked Save. Save again.");
		}
		// Either editor replaces the whole hours panel on success.
		if (form && form.closest("#progress-panel")) {
			var other = document.getElementById(form.id === "drive-form" ? "progress-form" : "drive-form");
			if (waiting.delete(other)) {
				showError(other, "Changed since you clicked Save. Save again.");
			}
		}
	}
	document.addEventListener("input", cancelEditedSave);
	document.addEventListener("change", cancelEditedSave);

	function clearFeedback(form) {
		var error = form.querySelector(".form-error");
		error.hidden = true;
		error.textContent = "";
		if (form.id === "progress-form" || form.id === "drive-form") {
			var progressSaved = document.querySelector("#progress-panel .save-feedback");
			if (progressSaved) {
				progressSaved.remove();
			}
			return;
		}
		var rowSaved = form.querySelector(".row-save-feedback");
		if (rowSaved) {
			var ok = document.createElement("span");
			ok.textContent = form.querySelector(".skill-link") ? "Save skill" : "OK";
			rowSaved.replaceWith(ok);
		}
	}

	// Confirm runs before hx-sync. A same-form repeat is left for
	// hx-sync to drop. A different form is held and issued only
	// after the in-flight save's response has been applied.
	document.addEventListener("htmx:confirm", function (event) {
		var form = saveForm(event.detail.elt);
		if (!form || active === form) {
			return;
		}
		if (form.closest("#progress-panel")) {
			var other = document.getElementById(form.id === "drive-form" ? "progress-form" : "drive-form");
			if (other && (active === other || waiting.has(other))) {
				event.preventDefault();
				showError(form, "Wait for the other hours save to finish.");
				return;
			}
		}
		if (!active && waiting.size === 0) {
			return;
		}
		event.preventDefault();
		if (!waiting.has(form)) {
			clearFeedback(form);
			waiting.set(form, event.detail.issueRequest);
		}
	});

	document.addEventListener("htmx:beforeRequest", function (event) {
		var form = saveForm(event.detail.elt);
		if (!form) {
			return;
		}
		active = form;
		// A swapped-out row no longer bubbles afterRequest to the document.
		form.addEventListener("htmx:afterRequest", function () {
			active = null;
			releaseNext();
		}, { once: true });
		var xhr = event.detail.xhr;
		clearFeedback(form);
		// A milestone celebration is one-time: a later successful save, skill
		// or hours, ends it. A rejected or failed save keeps the banner. Only
		// the banner present before this request goes, so one rendered by
		// this save's own response stays.
		var banner = document.querySelector("#progress-panel .milestone-banner");
		// htmx handles the response first: it swaps the row on success and
		// re-enables a rejected row's controls.
		xhr.addEventListener("loadend", function () {
			if (xhr.status >= 200 && xhr.status < 300) {
				if (banner && banner.isConnected) {
					banner.remove();
				}
				return;
			}
			var message = xhr.status === 400 ? xhr.responseText.trim() : "";
			showError(form, message || "Couldn’t confirm the save. Please try again in a moment.");
		});
	});

	// Load htmx only after the save queue can cancel edited drafts. During
	// rollout an older dashboard script will leave the new forms native.
	// Older pages already loaded htmx before this script.
	if (!window.htmx) {
		// Dynamic loading can miss DOMContentLoaded. At load the document
		// is complete, so htmx initializes the forms immediately.
		window.addEventListener("load", function () {
			var script = document.createElement("script");
			script.src = "/static/htmx.min.js";
			document.head.appendChild(script);
		}, { once: true });
	}
})();

// Recently mastered hides skills that are still in practice and
// orders the rest by sign-off date, newest first. Sheet order is
// the numbered road-test order. Only a checklist swap refreshes
// the view, and rows move only when that order changed, so a save
// does not steal focus from another skill.
(function () {
	var table = document.querySelector(".checklist-table");
	var buttons = document.querySelectorAll("[data-checklist-view]");
	var empty = document.getElementById("checklist-empty");
	if (!table || buttons.length === 0) {
		return;
	}
	document.documentElement.classList.add("has-checklist");

	function rows() {
		return Array.prototype.slice.call(table.querySelectorAll(".checklist-row"));
	}

	function masteredLabel(value) {
		var match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
		if (!match) {
			return "";
		}
		var year = Number(match[1]);
		var month = Number(match[2]);
		var day = Number(match[3]);
		var date = new Date(year, month - 1, day);
		if (date.getFullYear() !== year || date.getMonth() !== month - 1 || date.getDate() !== day) {
			return "";
		}
		return "Mastered " + date.toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric" });
	}

	function showEditedDate(input) {
		var text = input.parentNode && input.parentNode.querySelector(".mastered-status-text");
		if (!text) {
			return;
		}
		var label = masteredLabel(input.value);
		text.textContent = label;
		input.setAttribute("aria-label", label || "Mastered date");
	}

	function updateDateLabel(event) {
		if (event.target.name === "rated_on") {
			showEditedDate(event.target);
		}
	}
	table.addEventListener("input", updateDateLabel);
	table.addEventListener("change", updateDateLabel);

	function apply(view) {
		var list = rows();
		var sorted = list.slice().sort(function (a, b) {
			if (view === "recent") {
				var am = a.getAttribute("data-mastered") || "";
				var bm = b.getAttribute("data-mastered") || "";
				if (am !== bm) {
					return bm.localeCompare(am);
				}
			}
			return Number(a.getAttribute("data-order")) - Number(b.getAttribute("data-order"));
		});
		var visible = 0;
		sorted.forEach(function (row) {
			var show = view !== "recent" || row.hasAttribute("data-mastered");
			row.hidden = !show;
			if (show) {
				visible++;
			}
		});
		var sameOrder = list.every(function (row, i) { return row === sorted[i]; });
		if (!sameOrder) {
			var focus = document.activeElement;
			var range = null;
			if (focus && typeof focus.selectionStart === "number") {
				range = { start: focus.selectionStart, end: focus.selectionEnd };
			}
			sorted.forEach(function (row) {
				table.appendChild(row);
			});
			if (focus && document.contains(focus) && typeof focus.focus === "function") {
				focus.focus();
				if (range && typeof focus.setSelectionRange === "function") {
					focus.setSelectionRange(range.start, range.end);
				}
			}
		}
		if (empty) {
			empty.hidden = view !== "recent" || visible !== 0;
		}
		Array.prototype.forEach.call(buttons, function (button) {
			var on = button.getAttribute("data-checklist-view") === view;
			button.classList.toggle("is-selected", on);
			button.setAttribute("aria-pressed", on ? "true" : "false");
		});
	}

	Array.prototype.forEach.call(buttons, function (button) {
		button.addEventListener("click", function () {
			apply(button.getAttribute("data-checklist-view"));
		});
	});
	// Opening a skill never discards another row's draft. Remember expanded
	// rows across htmx replacements independently of one another.
	// data-expanded survives htmx restoring the server's class list at settle.
	const expanded = new Set();
	function reveal(id) {
		const row = document.getElementById(id);
		if (!row?.matches(".checklist-row")) return;
		if (row.hidden) apply("sheet");
		expanded.add(id);
		row.setAttribute("data-expanded", "");
		row.querySelector(".skill-link")?.setAttribute("aria-expanded", "true");
	}
	function followHash() {
		reveal(location.hash.slice(1));
	}
	if (table.querySelector(".skill-link")) {
		document.documentElement.classList.add("fold-skills");
		for (const link of table.querySelectorAll(".skill-link")) link.setAttribute("aria-expanded", "false");
		table.addEventListener("click", event => {
			const link = event.target.closest(".skill-link");
			if (!link) return;
			const row = link.closest(".checklist-row");
			if (expanded.delete(row.id)) {
				row.removeAttribute("data-expanded");
				link.setAttribute("aria-expanded", "false");
				return;
			}
			reveal(row.id);
			if (location.hash !== "#" + row.id) location.hash = row.id;
		});
		window.addEventListener("hashchange", followHash);
		followHash();
		// Restore a bookmarked skill after the browser restores scroll position.
		const initialHash = location.hash;
		window.addEventListener("pageshow", () => {
			if (initialHash.startsWith("#requirement-") && location.hash === initialHash) {
				document.getElementById(initialHash.slice(1))?.scrollIntoView();
			}
		}, { once: true });
	}
	// Saves replace the readiness card. Reveal the skill before the browser follows its link.
	document.addEventListener("click", function (event) {
		if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) {
			return;
		}
		const link = event.target.closest('a[href^="#requirement-"]');
		if (link) {
			apply("sheet");
			reveal(link.hash.slice(1));
		}
	});
	document.addEventListener("htmx:afterSwap", function (event) {
		var detail = event.detail || {};
		var target = detail.target;
		var elt = detail.elt;
		var inChecklist = target && target.closest && (target.closest(".checklist-table") || target.classList.contains("checklist-table"));
		var fromRow = elt && elt.closest && elt.closest(".checklist-row");
		if (!inChecklist && !fromRow) {
			return;
		}
		if (target?.matches(".checklist-row:not(.skill-row--good)") && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
			document.getElementById(target.id)?.querySelector(".rating-good i")?.animate(
				[{ transform: "scale(0.2)" }, { transform: "scale(1)" }], 300);
		}
		for (const id of expanded) {
			const row = document.getElementById(id);
			row?.setAttribute("data-expanded", "");
			row?.querySelector(".skill-link")?.setAttribute("aria-expanded", "true");
		}
		var selected = document.querySelector("[data-checklist-view].is-selected");
		if (selected) {
			apply(selected.getAttribute("data-checklist-view"));
		}
	});
})();

// Keep links usable as ordinary bookmarks, including without JavaScript.
(function () {
	const links = document.querySelectorAll(".top nav a");
	if (!links.length) return;
	document.addEventListener("click", event => {
		const menu = document.querySelector(".account");
		if (!menu) return;
		if (!menu.contains(event.target) || event.target.closest("a")) menu.open = false;
	});
	document.addEventListener("keydown", event => {
		const menu = document.querySelector(".account");
		if (event.key === "Escape" && menu?.open) {
			menu.open = false;
			menu.querySelector("summary").focus();
		}
	});

	function updateLocation() {
		const offset = window.innerWidth < 600 ? 48 : document.querySelector(".top").offsetHeight + 72;
		let current = links[0];
		for (const link of links) {
			const section = document.querySelector(link.hash);
			if (section && section.getBoundingClientRect().top <= offset) current = link;
		}
		document.querySelector(".top").classList.toggle("scrolled", scrollY > 8);
		const scroller = document.scrollingElement;
		if (scroller.clientHeight + scroller.scrollTop >= scroller.scrollHeight - 2) {
			current = links[links.length - 1];
		}
		for (const link of links) {
			if (link === current) link.setAttribute("aria-current", "location");
			else link.removeAttribute("aria-current");
		}
	}
	window.addEventListener("scroll", updateLocation, { passive: true });
	window.addEventListener("resize", updateLocation);
	document.addEventListener("htmx:afterSettle", updateLocation);
	updateLocation();
})();
