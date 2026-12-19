const params = new URLSearchParams(location.search);
const italian = params.has("lang") ? params.get("lang") === "it" : navigator.language.startsWith("it");
const lang = italian ? "it" : "en";
const variant = ["clock", "strip", "sheet"].find((v) => v === params.get("variant")) ?? "day";
const t = (key) => COPY[key][italian ? 1 : 0];
const $$ = (selector) => document.querySelectorAll(selector);

for (const [key, pair] of Object.entries(COPY)) console.assert(pair.length === 2 && pair.every(Boolean), `copy.js: ${key} needs both languages`);

// Heights at each width, so nothing moves as an image loads: [desktop w, h, phone w, h].
const SIZES = {
  today: { en: [2560, 1600, 780, 1688], it: [2560, 1600, 780, 1688] },
  plan: { en: [1592, 927, 716, 999], it: [1592, 927, 716, 927] },
  day: { en: [1648, 1056, 764, 1024], it: [1648, 1056, 764, 976] },
  change: { en: [1600, 1392, 716, 1655], it: [1600, 1353, 716, 1321] },
  assumed: { en: [1648, 472, 764, 472], it: [1648, 472, 764, 472] },
  run: { en: [1248, 1132, 748, 1424], it: [1248, 1228, 748, 1664] },
};

const linkTo = (changes) => {
  const next = new URLSearchParams({ lang, variant, ...changes });
  return `?${next}`;
};

/* ── build the page ── */

document.documentElement.lang = lang;
document.title = t("title");
for (const el of $$("[data-variant]")) el.dataset.variant === variant ? (el.hidden = false) : el.remove();
for (const el of $$("[data-part]")) el.append(document.getElementById(`part-${el.dataset.part}`).content.cloneNode(true));
for (const el of $$("[data-batch]")) el.append(document.getElementById("part-batch").content.cloneNode(true));
for (const el of $$("[data-t]")) el.innerHTML = t(el.dataset.t);
for (const el of $$("[data-label]")) el.setAttribute("aria-label", t(el.dataset.label));

for (const figure of $$("[data-shot]")) {
  const name = figure.dataset.shot;
  const [w, h, pw, ph] = SIZES[name][lang];
  const alt = t(`alt${name[0].toUpperCase()}${name.slice(1)}`);
  const phoneOnly = figure.closest("[data-phone]"); // a phone's screen at every width
  figure.insertAdjacentHTML("afterbegin", `<picture>
    <source media="${phoneOnly ? "all" : "(width < 640px)"}" srcset="shots/${name}-${lang}-phone.png" width="${pw}" height="${ph}">
    <img src="shots/${name}-${lang}-desktop.png" width="${w}" height="${h}" alt="${alt}"${"eager" in figure.dataset ? "" : ' loading="lazy"'}>
  </picture>`);
}

for (const a of $$("[data-lang]")) {
  a.href = linkTo({ lang: a.dataset.lang });
  if (a.dataset.lang === lang) a.setAttribute("aria-current", "true");
}
for (const a of $$("[data-go]")) {
  a.href = linkTo({ variant: a.dataset.go });
  if (a.dataset.go === variant) a.setAttribute("aria-current", "page");
}

const NOT_YET = { demo: "The demo isn’t built yet.", signin: "Sign in is a placeholder.", video: "The video isn’t recorded yet." };
for (const el of $$("[data-placeholder]")) {
  el.addEventListener("click", (event) => {
    event.preventDefault();
    document.getElementById("proto-says").textContent = NOT_YET[el.dataset.placeholder];
  });
}

const powers = document.getElementById("powers");
if (powers) {
  const who = ["claude", "app", "you"];
  const can = { w1: ["claude"], w2: ["app"], w3: ["you"], w4: ["you"] };
  powers.innerHTML = `<thead><tr><th scope="col">${t("powersHead")}</th>${who.map((w) => `<th scope="col">${t(w)}</th>`).join("")}</tr></thead>
    <tbody>${Object.entries(can).map(([what, able]) => `<tr><th scope="row">${t(what)}</th>${who.map((w) => {
      const yes = able.includes(w);
      return `<td><i class="can${yes ? " can-yes" : ""}" aria-hidden="true"></i><span class="sr-only">${t(yes ? "yes" : "no")}</span></td>`;
    }).join("")}</tr>`).join("")}</tbody>`;
}

/* ── the clock ── */

const hours = [...$$("[data-at]")];
if (hours.length) {
  const still = matchMedia("(prefers-reduced-motion: reduce)");
  const sideways = matchMedia("(width >= 900px) and (height >= 640px) and (prefers-reduced-motion: no-preference)");
  const id = (name) => document.getElementById(name);
  const days = italian ? ["Mercoledì", "Giovedì"] : ["Wednesday", "Thursday"];
  const at = (hour) => Number(hour.dataset.at);

  // Day and Clock: hold an hour while its part is read, and run to the next as that one comes
  // up the screen, from `from` to `to` screens down.
  const held = (from, to) => () => {
    let minute = at(hours[0]);
    for (const hour of hours.slice(1)) {
      const top = hour.getBoundingClientRect().top / innerHeight;
      const way = still.matches ? Number(top < to + 0.1) : Math.min(1, Math.max(0, (from - top) / (from - to)));
      minute += (at(hour) - minute) * way;
      if (way < 1) break;
    }
    return minute;
  };

  // Strip: the page is the hours, so the time is where the now line falls between two of them.
  const walked = () => {
    const walk = id("walk");
    const track = id("track");
    if (sideways.matches) {
      const far = track.scrollWidth - innerWidth;
      walk.style.height = `${far + innerHeight}px`;
      track.style.translate = `${-Math.min(far, Math.max(0, -walk.getBoundingClientRect().top))}px 0`;
    } else {
      walk.style.height = track.style.translate = "";
    }
    const line = sideways.matches ? id("now-line").getBoundingClientRect().left : id("walk-bar").getBoundingClientRect().bottom;
    const spots = hours.map((hour) => {
      const box = hour.getBoundingClientRect();
      return (sideways.matches ? box.left : box.top) - line;
    });
    const next = spots.findIndex((spot) => spot > 0.5);
    if (next === 0) return at(hours[0]);
    if (next < 0) return at(hours.at(-1));
    const way = -spots[next - 1] / (spots[next] - spots[next - 1]);
    return at(hours[next - 1]) + (at(hours[next]) - at(hours[next - 1])) * way;
  };

  const minuteNow = { day: held(0.7, 0.35), clock: held(1.7, 0.9), strip: walked }[variant];

  const show = () => {
    const minute = Math.round(minuteNow());
    const ofDay = minute % 1440;
    const h = Math.floor(ofDay / 60);
    const mm = String(ofDay % 60).padStart(2, "0");
    id("clock").textContent = italian ? `${String(h).padStart(2, "0")}:${mm}` : `${h % 12 || 12}:${mm}`;
    id("clock-half").textContent = italian ? "" : h < 12 ? "am" : "pm";
    id("clock-day").textContent = days[Math.floor(minute / 1440)];
    const now = id("now"); // Day's small strip, which starts at 6:00
    if (!now) return;
    now.parentElement.classList.toggle("is-thursday", minute >= 1440);
    now.hidden = ofDay < 360;
    now.style.setProperty("--from", ofDay / 60);
  };

  let waiting = false;
  const ask = () => {
    if (waiting) return;
    waiting = true;
    requestAnimationFrame(() => { waiting = false; show(); });
  };
  addEventListener("scroll", ask, { passive: true });
  addEventListener("resize", ask);
  addEventListener("load", ask); // the track's width waits for its images
  show();
}
