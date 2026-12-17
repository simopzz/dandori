if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js");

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

// ---- The Plan grid -------------------------------------------------------------------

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

// The Run's live line (#661): counts in the browser from each phase event's seconds, so it
// ticks on whatever clock the server runs, and says so plainly after 30 s without a word.
customElements.define(
	"d-run-live",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			whenParsed(() => this.start(), this.stop.signal);
		}

		start() {
			this.log = this.closest(".conversation").querySelector(
				".conversation-lines",
			);
			[this.lead, this.rest] = this.querySelector(
				".conversation-live-text",
			).children;
			this.onPhase = (e) => {
				const now = Date.now();
				const next = JSON.parse(e.detail.data);
				// In one phase the earlier start wins: a clock standing still says 0.
				this.phaseAt = Math.min(
					next.kind === this.phase?.kind
						? this.phaseAt
						: Number.POSITIVE_INFINITY,
					now - next.for * 1000,
				);
				this.phase = next;
				this.heardAt = next.heard == null ? null : now - next.heard * 1000;
				this.show();
			};
			this.log.addEventListener(this.dataset.event, this.onPhase);
			this.timer = setInterval(() => this.show(), 1000);
		}

		disconnectedCallback() {
			this.stop.abort();
			clearInterval(this.timer);
			this.log?.removeEventListener(this.dataset.event, this.onPhase);
		}

		show() {
			if (!this.phase) return;
			const clock = (ms) => {
				const s = Math.max(0, Math.floor(ms / 1000));
				return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
			};
			const ago = (ms) =>
				ms < 60000 ? `${Math.max(0, Math.floor(ms / 1000))} s` : clock(ms);
			const now = Date.now();
			const quiet = this.phase.asked ? now - (this.heardAt ?? this.phaseAt) : 0;
			this.lead.textContent = `${this.dataset.working} · ${this.phase.line} · ${clock(now - this.phaseAt)}`;
			if (!this.phase.asked) this.rest.textContent = "";
			else if (quiet >= 30000)
				this.rest.textContent = `. ${this.dataset.silent.replace("%s", ago(quiet))}`;
			else
				this.rest.textContent = `, ${this.heardAt == null ? this.dataset.noWord : this.dataset.lastWord.replace("%s", ago(quiet))}`;
			this.toggleAttribute("data-quiet", quiet >= 30000);
		}
	},
);
