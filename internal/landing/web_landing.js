// d-walk-clock tells, in the landing page's bar, the hour of the part under it: the last
// one whose top has reached the bar. The server renders the first, for no script.
customElements.define(
	"d-walk-clock",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			const { signal } = this.stop;
			const tell = () => {
				const line = this.getBoundingClientRect().bottom;
				const parts = [...document.querySelectorAll("[data-walk-time]")];
				// A part starts on a fraction of a pixel.
				const reached = parts.filter(
					(part) => part.getBoundingClientRect().top <= line + 1,
				);
				const { walkTime, walkDay } = (reached.at(-1) ?? parts[0]).dataset;
				this.querySelector(".walk-time").textContent = walkTime;
				this.querySelector(".walk-day").textContent = walkDay;
			};
			whenParsed(() => {
				tell();
				addEventListener("scroll", tell, { passive: true, signal });
				addEventListener("resize", tell, { signal });
			}, signal);
		}

		disconnectedCallback() {
			this.stop.abort();
		}
	},
);
