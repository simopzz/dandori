// d-walk moves the landing page's day sideways as the page scrolls down, a pixel for a
// pixel, where the screen is large and its pointer isn't a finger; elsewhere the day runs
// down the page. Its clock tells the hour of the part at the now line, the last to reach it.
customElements.define(
	"d-walk",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			const { signal } = this.stop;
			const sideways = matchMedia(
				"(width >= 900px) and (height >= 640px) and (pointer: fine) and (prefers-reduced-motion: no-preference)",
			);
			const turn = () =>
				this.toggleAttribute("data-sideways", sideways.matches);
			// Before the first paint.
			turn();
			whenParsed(() => {
				const lane = this.querySelector(".walk-lane");
				const now = this.querySelector(".walk-now");
				const parts = [...this.querySelectorAll("[data-walk-time]")];
				let left = 0;

				const tell = () => {
					const edge = sideways.matches ? "left" : "top";
					const line = now.getBoundingClientRect()[edge];
					// A part starts on a fraction of a pixel.
					const reached = parts.filter(
						(part) => part.getBoundingClientRect()[edge] <= line + 1,
					);
					const { walkTime, walkDay } = (reached.at(-1) ?? parts[0]).dataset;
					this.querySelector(".walk-time").textContent = walkTime;
					this.querySelector(".walk-day").textContent = walkDay;
				};
				const follow = () => {
					if (sideways.matches) {
						// Find-in-page and focus scroll the lane itself: the page catches up.
						if (Math.abs(lane.scrollLeft - left) > 1) {
							scrollBy(0, this.getBoundingClientRect().top + lane.scrollLeft);
						}
						lane.scrollLeft = -this.getBoundingClientRect().top;
						left = lane.scrollLeft;
					}
					tell();
				};
				const measure = () => {
					turn();
					const far = lane.scrollWidth - lane.clientWidth;
					this.style.height = sideways.matches ? `calc(100dvh + ${far}px)` : "";
					left = lane.scrollLeft;
					follow();
				};

				measure();
				addEventListener("resize", measure, { signal });
				sideways.addEventListener("change", measure, { signal });
				addEventListener("scroll", follow, { passive: true, signal });
				lane.addEventListener("scroll", follow, { passive: true, signal });
				// A swipe the day can't follow stays the browser's, for Back and Forward.
				this.addEventListener(
					"wheel",
					(e) => {
						if (!sideways.matches || Math.abs(e.deltaX) <= Math.abs(e.deltaY)) {
							return;
						}
						const { top, bottom } = this.getBoundingClientRect();
						const ahead = bottom - innerHeight;
						if (top > 1 || ahead < -1) return;
						const by = Math.max(top, Math.min(ahead, e.deltaX));
						if (Math.abs(by) < 1) return;
						e.preventDefault();
						scrollBy(0, by);
					},
					{ passive: false, signal },
				);
			}, signal);
		}

		disconnectedCallback() {
			this.stop.abort();
		}
	},
);
