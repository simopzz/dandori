# Landing page prototypes

Throwaway prototypes of Dandori's landing page, in English and Italian: Day, two bolder versions of it (Clock and Strip), and Sheet.

## Open it

From the repo root:

```sh
python3 -m http.server 8137 --bind 127.0.0.1 --directory prototype/landing
```

Serve this folder, never the repo root: that would also serve `.env`.

- Day: <http://127.0.0.1:8137/?variant=day&lang=en>
- Clock: <http://127.0.0.1:8137/?variant=clock&lang=en>
- Strip: <http://127.0.0.1:8137/?variant=strip&lang=en>
- Sheet: <http://127.0.0.1:8137/?variant=sheet&lang=en>

Use `lang=it` for Italian. Without it the page follows the browser's language, and English is the fallback.
The dashed box at the bottom right switches version. It isn't part of the design, and it says so when you press a placeholder (demo, sign in, video).

`copy.js` has every word, English beside Italian. `app` is a symlink to `internal/web/static`, so the page uses the real stylesheet and fonts.

## Day (`?variant=day`)

**Idea.** The page is one Wednesday. A clock and the app's day strip stay at the top and run as you scroll: 7:30, 12:30, 15:00, 18:55, then Thursday at 9:00. Each stop shows one idea at the hour it happens. The screenshots already tell this story: the lasagne that the Friday invitation brings into the plan is the one that comes out of the freezer that night. Orange is the page's "now", as in the app.

**Words.** The title is something the app tells you: "Dinner's at 7:30. Start cooking at 6:55." The line under it explains the product. Headings are events in the day, not features.

**Weak spot.** It's long, and the part about the AI comes last.

## Strip (`?variant=strip`), the one I'd pick

**Idea.** Day's small strip becomes the page. You walk through Wednesday along the app's own strip, at the height of the screen: each meal is a block of its colour, and what happens next is in the space after it. Scrolling down moves the day sideways past a fixed orange now line, and the clock reads the time under that line. The title is a piece of the strip too: "Start cooking at 6:55." on ink, up to "Dinner's at 7:30." on dinner's blue.

On a phone, in a window under 900px wide or 640px tall, or with reduced motion, the same strip runs down the page instead.

**Words.** Day's, with the title in the order it happens.

**Weak spot.** Sideways movement on a vertical scroll surprises some people, and a wide screenshot is never seen whole next to its heading at 1280px.

## Clock (`?variant=clock`)

**Idea.** The time is the biggest thing on the page. The title ends in a huge orange 6:55. After it, a clock as wide as the screen stands still behind the page, which is cut open between one hour and the next. It runs in each gap and stops on the hour of the part that follows.

**Words.** Day's.

**Weak spot.** The gaps make it about twice as long as Day, at some 11,500px on a desktop.

## Sheet (`?variant=sheet`)

**Idea.** A one-sheet for someone with a minute. On a desktop the pitch and the demo button stay in view in an ink column, as the app's rail does. Beside it are four objections to meal plans, each with a one-line answer, that open to show the screen. A table then shows what Claude, the app and you can each do.

**Words.** It argues: "A meal plan that survives your week." The headings are things people say, and the answers are short.

**Weak spot.** Three of the four screenshots are a click away. On a phone the column isn't sticky, so the demo button is only at the top and the end.

## Screenshots

- `change-it-phone.png` is rebuilt. The original was captured scrolled a little sideways, which cut off Thursday. Its top is the original; the grid is cropped from the Italian desktop shot. Retake it for the real page.
- In Day, the black "Same batch" arrow over the plan is drawn by the page, and a note says so.

## Checked

In Brave, every version in both languages:

- Looked at 390px and 1280px. Measured 320, 900, 1440 and 1920px for sideways scrolling: none.
- Tab order and visible focus, opening an objection by keyboard, heading order in Day, Clock and Strip, reduced motion in Day (the clock jumps) and Strip (it runs down the page), the language fallback, and no requests to other sites.
- The claims about checks, against ADR-0018.

## Not checked

- Strip with a trackpad, a mouse wheel or a finger: I moved it by script only.
- Safari, Firefox, a real phone, a screen reader, 200% zoom or forced colours.
- The Italian, by another native reader.
- The external links. `#how-its-built` isn't in the README yet.
- The words about the demo and the video, since neither exists: "No sign-up", "a temporary kitchen", "Under a minute, silent, with captions".
- Loading speed. The screenshots are full-size PNGs, and the words need JavaScript.
