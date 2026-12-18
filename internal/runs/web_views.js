// d-run-live counts in the browser from each phase event's seconds, so it
// ticks on whatever clock the server runs, and says so plainly after 30 s without a word.
customElements.define(
	"d-run-live",
	class extends HTMLElement {
		connectedCallback() {
			this.stop = new AbortController();
			whenParsed(() => this.start(), this.stop.signal);
		}

		start() {
			[this.lead, this.rest] = this.querySelector(
				".conversation-live-text",
			).children;
			const log = this.closest(".conversation").querySelector(
				".conversation-lines",
			);
			const onPhase = (e) => {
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
			log.addEventListener(this.dataset.event, onPhase, {
				signal: this.stop.signal,
			});
			this.timer = setInterval(() => this.show(), 1000);
		}

		disconnectedCallback() {
			this.stop.abort();
			clearInterval(this.timer);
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
			this.toggleAttribute("data-gone-silent", quiet >= 30000);
		}
	},
);
