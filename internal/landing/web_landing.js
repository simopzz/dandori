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
				// The part at the now line, and how far through it: undefined off the walk.
				let place;

				const along = (element) => {
					const { left, top, width, height } = element.getBoundingClientRect();
					return sideways.matches
						? { start: left, size: width }
						: { start: top, size: height };
				};
				const tell = () => {
					const line = along(now).start;
					// A part starts on a fraction of a pixel.
					const reached = parts.filter((part) => along(part).start <= line + 1);
					const part = reached.at(-1) ?? parts[0];
					const { walkTime, walkDay } = part.dataset;
					this.querySelector(".walk-time").textContent = walkTime;
					this.querySelector(".walk-day").textContent = walkDay;
					const { top, bottom } = this.getBoundingClientRect();
					const { start, size } = along(part);
					place =
						top <= 0 && bottom > 0
							? { part, through: (line - start) / size }
							: undefined;
				};
				const slide = () => {
					lane.scrollLeft = -this.getBoundingClientRect().top;
					left = lane.scrollLeft;
				};
				const follow = () => {
					if (sideways.matches) {
						// Find-in-page and focus scroll the lane itself: the page catches up.
						if (Math.abs(lane.scrollLeft - left) > 1) {
							scrollBy(0, this.getBoundingClientRect().top + lane.scrollLeft);
						}
						slide();
					}
					tell();
				};
				const measure = () => {
					turn();
					const far = lane.scrollWidth - lane.clientWidth;
					this.style.height = sideways.matches ? `calc(100dvh + ${far}px)` : "";
					if (sideways.matches) slide();
					if (place) {
						const { start, size } = along(place.part);
						scrollBy(0, start + place.through * size - along(now).start);
					}
					if (sideways.matches) slide();
					tell();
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

// d-video plays the landing page's video over its still, fetching nothing of it until
// pressed. One that fails leaves the still, and its story as text.
customElements.define(
	"d-video",
	class extends HTMLElement {
		connectedCallback() {
			// Before the first paint, or the story would flash.
			this.toggleAttribute("data-playable", true);
			whenParsed(() => {
				const play = this.querySelector(".video-play");
				const video = this.querySelector("video");
				play.addEventListener("click", () => {
					// As the still's: the phone's under 640px.
					const { phone, desktop } = this.dataset;
					video.src = matchMedia("(width < 640px)").matches ? phone : desktop;
					// The browser covers the still in grey until the first frame.
					video.poster = this.querySelector("img").currentSrc;
					video.hidden = false;
					video.focus();
					play.hidden = true;
					// A failure comes as an error event too.
					video.play().catch(() => {});
				});
				video.addEventListener("error", () => {
					if (document.fullscreenElement) document.exitFullscreen();
					const focused = document.activeElement === video;
					video.hidden = true;
					this.toggleAttribute("data-playable", false);
					if (focused) this.querySelector(".video-story").focus();
				});
			});
		}
	},
);
