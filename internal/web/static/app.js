if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js");

// ---- The Plan grid -------------------------------------------------------------------

// app.js loads blocking, so on a full page load an element upgrades at its opening tag,
// before its children are parsed: whenParsed holds `start` until they are. A boosted
// swap inserts whole fragments, so it starts at once.
const whenParsed = (start, signal) => {
	if (document.readyState === "loading") {
		document.addEventListener("DOMContentLoaded", start, {
			once: true,
			signal,
		});
	} else {
		start();
	}
};

// d-plan-grid is the grid's scrolling box. It widens the days so a whole number of them
// fills the box after the Slot column, starts scrolled to the chosen day or else today,
// and works the bar before it, which counts the days out of view on each side and slides
// a page of them. It reads the days each time, as choosing one morphs them.
customElements.define(
	"d-plan-grid",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			whenParsed(() => this.start(), this.stop.signal);
		}

		start() {
			const { signal } = this.stop;
			const bar = this.previousElementSibling;
			const [earlier, more] = bar.children;
			const corner = () => this.querySelector(".grid-corner");

			const fit = () => {
				this.style.removeProperty("--day-column");
				const day = this.querySelector("thead .grid-day");
				if (
					!day ||
					this.querySelector("table").offsetWidth <= this.clientWidth + 1
				)
					return;
				const room = this.clientWidth - corner().offsetWidth;
				const shown = Math.max(1, Math.floor(room / day.offsetWidth));
				this.style.setProperty("--day-column", `${room / shown}px`);
			};

			const today =
				this.querySelector("thead .grid-chosen") ??
				this.querySelector("thead .grid-today");
			const toToday = () => {
				const sticky = corner().getBoundingClientRect().right;
				// To, not by: snapping takes a scroll by even a fraction to the next day.
				if (today && this.scrollWidth > this.clientWidth) {
					this.scrollTo({
						left: this.scrollLeft + today.getBoundingClientRect().left - sticky,
						behavior: "instant",
					});
				}
			};

			// A day cut at an edge counts as out of view.
			const read = () => {
				const days = [...this.querySelectorAll("thead .grid-day")].map((th) =>
					th.getBoundingClientRect(),
				);
				const start = corner().getBoundingClientRect().right;
				const end =
					this.getBoundingClientRect().left +
					this.clientLeft +
					this.clientWidth;
				return {
					days,
					start,
					room: end - start,
					before: days.filter((d) => d.left < start - 1),
					after: days.filter((d) => d.right > end + 1),
				};
			};
			const say = (button, n) => {
				if (!n && button === document.activeElement)
					this.focus({ preventScroll: true });
				button.style.visibility = n ? "" : "hidden";
				button.querySelector("span").textContent = (
					n === 1 ? button.dataset.one : button.dataset.many
				).replace("%d", n);
			};
			const count = () => {
				const { days, room, before, after } = read();
				bar.hidden =
					!days.length || days.at(-1).right - days[0].left <= room + 1;
				say(earlier, before.length);
				say(more, after.length);
			};
			const slideTo = (day, start) =>
				day && this.scrollBy({ left: day.left - start });
			earlier.addEventListener(
				"click",
				() => {
					const { days, start, room, before } = read();
					const last = before.at(-1);
					slideTo(
						last && (days.find((d) => last.right - d.left <= room + 1) ?? last),
						start,
					);
				},
				{ signal },
			);
			more.addEventListener(
				"click",
				() => {
					const { start, after } = read();
					slideTo(after[0], start);
				},
				{ signal },
			);

			fit();
			toToday();
			addEventListener("load", toToday, { once: true, signal });
			this.addEventListener("scroll", count, { passive: true, signal });
			this.resized = new ResizeObserver(() => {
				fit();
				count();
			});
			this.resized.observe(this);
			count();
		}

		disconnectedCallback() {
			this.stop.abort();
			this.resized?.disconnect();
		}
	},
);

// d-show-repeats keeps the legend's show-repeats choice in this browser, and sets its
// checkbox as the legend loads, a swap included: the choice is the User's own, of how
// the grid looks.
customElements.define(
	"d-show-repeats",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			whenParsed(() => {
				const box = this.querySelector("input");
				box.checked = localStorage.getItem("dandori.show-repeats") !== "no";
				box.onchange = () =>
					localStorage.setItem(
						"dandori.show-repeats",
						box.checked ? "yes" : "no",
					);
			}, this.stop.signal);
		}

		disconnectedCallback() {
			this.stop.abort();
		}
	},
);

// ---- end of the Plan grid ------------------------------------------------------------
