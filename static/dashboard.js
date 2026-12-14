// htmx does not swap error responses, so show a rejected save's plain-text
// message in the form that sent it. The clear-rating button's requests
// belong to its row. Each form sends one save at a time (hx-sync and
// hx-disabled-elt on the form), so a second save from the same form is
// dropped rather than queued. Hours and skill responses both replace
// the readiness card, so a save from another form waits until the one
// in flight has been applied. An older response then cannot overwrite
// a newer change.
(function () {
	var forms = "#progress-form, .checklist-row";
	var inflight = new Set();
	var waiting = [];

	function saveForm(elt) {
		return elt && elt.closest ? elt.closest(forms) : null;
	}

	function releaseNext() {
		// A released save can fail to start: the field was edited
		// invalid while it waited, or its row was already replaced.
		// Skip it and keep going, or later saves stay queued.
		while (inflight.size === 0 && waiting.length > 0) {
			var next = waiting.shift();
			if (!next.form.isConnected) {
				continue;
			}
			next.issue(true);
		}
	}

	function waitingOn(form) {
		for (var i = 0; i < waiting.length; i++) {
			if (waiting[i].form === form) {
				return true;
			}
		}
		return false;
	}

	function clearFeedback(form) {
		var error = form.querySelector(".form-error");
		error.hidden = true;
		error.textContent = "";
		if (form.id === "progress-form") {
			var progressSaved = document.querySelector("#progress-panel .save-feedback");
			if (progressSaved) {
				progressSaved.remove();
			}
			return;
		}
		var rowSaved = form.querySelector(".row-save-feedback");
		if (rowSaved) {
			var ok = document.createElement("span");
			ok.textContent = "OK";
			rowSaved.replaceWith(ok);
		}
	}

	// Confirm runs before hx-sync. A same-form repeat is left for
	// hx-sync to drop. A different form is held and issued only
	// after the in-flight save's response has been applied.
	document.addEventListener("htmx:confirm", function (event) {
		var form = saveForm(event.detail.elt);
		if (!form || inflight.has(form)) {
			return;
		}
		// This form is already waiting, and it has no request yet
		// for hx-sync to drop. Discard the repeat.
		if (waitingOn(form)) {
			event.preventDefault();
			return;
		}
		if (inflight.size === 0 && waiting.length === 0) {
			return;
		}
		event.preventDefault();
		waiting.push({ form: form, issue: event.detail.issueRequest });
	});

	document.addEventListener("htmx:beforeRequest", function (event) {
		var form = saveForm(event.detail.elt);
		if (!form) {
			return;
		}
		if (!inflight.has(form)) {
			inflight.add(form);
			// The listener sits on the form that issued the save. htmx
			// swaps a skill row out of the document before afterRequest,
			// and a detached node does not bubble to document.
			form.addEventListener("htmx:afterRequest", function onDone() {
				form.removeEventListener("htmx:afterRequest", onDone);
				inflight.delete(form);
				releaseNext();
			});
		}
		var xhr = event.detail.xhr;
		clearFeedback(form);
		// A milestone celebration is one-time: a later successful save, skill
		// or hours, ends it. A rejected or failed save keeps the banner. Only
		// the banner present before this request goes, so one rendered by
		// this save's own response stays.
		var banner = document.querySelector("#progress-panel .milestone-banner");
		// htmx handles the response first: it swaps the row on success and
		// re-enables a rejected row's controls.
		xhr.addEventListener("load", function () {
			if (xhr.status >= 200 && xhr.status < 300) {
				if (banner && banner.isConnected) {
					banner.remove();
				}
				return;
			}
			if (xhr.status !== 400) {
				return;
			}
			var error = form.querySelector(".form-error");
			error.textContent = xhr.responseText.trim();
			error.hidden = error.textContent === "";
		});
	});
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

	table.addEventListener("input", function (event) {
		if (event.target && event.target.name === "rated_on") {
			showEditedDate(event.target);
		}
	});
	table.addEventListener("change", function (event) {
		if (event.target && event.target.name === "rated_on") {
			showEditedDate(event.target);
		}
	});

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
		var sameOrder = list.length === sorted.length;
		for (var i = 0; sameOrder && i < sorted.length; i++) {
			if (list[i] !== sorted[i]) {
				sameOrder = false;
			}
		}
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
	// Saves replace the readiness card. Reveal the skill before the browser follows its link.
	document.addEventListener("click", function (event) {
		if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) {
			return;
		}
		if (event.target.closest('#road-test-readiness a[href^="#requirement-"]')) {
			apply("sheet");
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
		var selected = document.querySelector("[data-checklist-view].is-selected");
		if (selected) {
			apply(selected.getAttribute("data-checklist-view"));
		}
	});
})();
