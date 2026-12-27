// The server draws the exact saved route. Only drafts and in-between frames
// need the half-hour index into the simplified SVG line.
(function () {
	"use strict";
	const road = document.getElementById("road");
	if (!road) return;
	const reduced = matchMedia("(prefers-reduced-motion: reduce)");
	const scene = road.querySelector(".scene");
	let snapshot, state, frame, path, length;

	function distance(minutes) {
		const index = Math.min(minutes / 30, state.marks.length - 1);
		const i = Math.floor(index);
		const start = state.marks[i];
		return (start + (index - i) * (state.marks[Math.ceil(index)] - start)) * length;
	}

	document.addEventListener("permitpal:draft", ({ detail }) => {
		const count = Math.min(detail.day + detail.night, state.weekLeft);
		road.dataset.draft = count;
		const draft = document.getElementById("draft-route");
		const from = distance(state.minutes);
		const to = distance(state.minutes + count);
		draft.setAttribute("d", to > from ? path.getAttribute("d") : "");
		draft.style.strokeDasharray = "0 " + from + " " + (to - from) + " " + length;
		document.querySelector(".week .rail i").style.width = (600 - state.weekLeft + count) / 6 + "%";
		// CreditHours reserves night first. Even a full week can trade day for night.
		document.querySelector(".night .rail i").style.width =
			Math.min(600, state.night + detail.night) / 6 + "%";
	});

	function roll(minutes, direction) {
		const groups = document.querySelectorAll(".digits");
		const numbers = [Math.floor(minutes / 60), minutes % 60];
		groups.forEach((group, i) => {
			const digits = String(numbers[i]).padStart(2, "0");
			if (group.textContent === digits) return;
			while (group.children.length < digits.length) group.prepend(document.createElement("b"));
			while (group.children.length > digits.length) group.firstElementChild.remove();
			Array.from(group.children).forEach((slot, j) => {
				if (slot.textContent !== digits[j]) {
					const numeral = document.createElement("span");
					numeral.textContent = digits[j];
					slot.replaceChildren(numeral);
					if (!reduced.matches) {
						numeral.animate([{ transform: "translateY(" + direction * 45 + "%)" },
							{ transform: "translateY(0)" }], 65);
					}
				}
			});
		});
	}

	function travel(old) {
		cancelAnimationFrame(frame);
		if (!old || old.credited === state.credited || reduced.matches) {
			if (Number(road.dataset.minutes) !== state.minutes) road.dataset.minutes = state.minutes;
			return;
		}
		const covered = document.getElementById("covered");
		const reveal = document.getElementById("reveal");
		const direction = Math.sign(state.credited - old.credited);
		const car = document.getElementById("car");
		const saved = covered.getAttribute("d");
		const target = car.getAttribute("transform");
		covered.setAttribute("d", path.getAttribute("d"));
		document.getElementById("after-dark").setAttribute("mask", "url(#travel-mask)");
		const start = performance.now();
		function draw(now) {
			const t = Math.min(1, (now - start) / 900);
			const progress = t * t * (3 - 2 * t);
			const interpolate = key => old[key] + (state[key] - old[key]) * progress;
			if (t < 1 && !reduced.matches) {
				const at = distance(interpolate("minutes"));
				const point = path.getPointAtLength(at);
				covered.style.strokeDasharray = reveal.style.strokeDasharray = at + " " + length;
				car.setAttribute("transform", "translate(" + point.x + " " + point.y + ")");
				// Publish the final minute only once the exact server position is restored.
				const round = direction > 0 ? Math.floor : Math.ceil;
				roll(round(interpolate("credited")), direction);
				road.dataset.minutes = round(interpolate("minutes"));
				frame = requestAnimationFrame(draw);
				return;
			}
			covered.setAttribute("d", saved);
			covered.style.strokeDasharray = "";
			document.getElementById("after-dark").removeAttribute("mask");
			car.setAttribute("transform", target);
			roll(state.credited, direction);
			road.dataset.minutes = state.minutes;
			if (!reduced.matches) {
				for (const shield of document.querySelectorAll(".route-shield.reached")) {
					if (Number(shield.dataset.hour) * 60 > old.minutes)
						shield.animate([{ filter: "brightness(1)" }, { filter: "brightness(2)" }, { filter: "brightness(1)" }], 450);
				}
			}
		}
		draw(start);
	}

	async function showLandscape(node, previous) {
		const view = node.querySelector(".destination")?.content.firstElementChild;
		const current = scene.firstElementChild;
		if (view) {
			view.style.opacity = 0;
			view.setAttribute("aria-hidden", "true");
			scene.append(view);
		}
		const next = view || current;
		try {
			await Promise.all(Array.from(next.querySelectorAll("img"), img => img.decode()));
			if (node !== snapshot) return;
			if (view && !reduced.matches && (previous.scene !== state.scene || previous.night !== state.night)) {
				await view.animate([{ opacity: 0 }, { opacity: 1 }],
					{ duration: previous.scene === state.scene ? 400 : 700 }).finished;
			}
		} catch {
			// A missing frame must not block the map, the sign or a later save.
			// Resizing across the phone breakpoint can also interrupt decode().
			// A new source can still load successfully.
			for (const img of next.querySelectorAll("img")) {
				if (img.complete && !img.naturalWidth) {
					img.style.visibility = "hidden";
					img.addEventListener("load", () => { img.style.visibility = ""; }, { once: true });
				}
			}
		}
		if (node !== snapshot) return;
		if (view) {
			view.style.opacity = "";
			current.remove();
			view.removeAttribute("aria-hidden");
		}
		road.dataset.scene = state.scene;
		road.dataset.lamps = state.lamps;
		road.dataset.ready = true;
		const upcoming = node.querySelector(".upcoming");
		if (upcoming) {
			const preload = () => {
				if (node !== snapshot) return;
				const picture = upcoming.content.firstElementChild;
				picture.querySelector("img").fetchPriority = "low";
				node.append(picture);
			};
			if (window.requestIdleCallback) requestIdleCallback(preload);
			else setTimeout(preload, 1000);
		}
	}

	function update() {
		const node = document.getElementById("road-state");
		if (node === snapshot) return;
		const previous = state;
		snapshot = node;
		state = JSON.parse(node.dataset.road);
		path = document.getElementById("highway");
		length = path.getTotalLength();
		travel(previous);
		// A rapid second save can overtake a pending decode or fade.
		while (scene.children.length > 1) scene.lastElementChild.remove();
		road.dataset.ready = false;
		showLandscape(node, previous);
	}
	document.addEventListener("htmx:afterSwap", update);
	update();
})();
