package devserver

import (
	"fmt"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

// TextIn is the text whole inside `clip` with nothing over it or, when `cut`, all that is
// even partly inside, covered or not. It is as written, whatever text-transform makes it.
func TextIn(page playwright.Page, clip playwright.Rect, cut bool) (string, error) {
	text, err := page.Evaluate(`({ cut, ...clip }) => {
		const right = clip.x + clip.width, bottom = clip.y + clip.height;
		const nodes = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
		const range = document.createRange();
		let text = "";
		while (nodes.nextNode()) {
			const node = nodes.currentNode;
			range.selectNodeContents(node);
			const lines = [...range.getClientRects()].filter(r => r.width > 0);
			if (cut) {
				if (node.parentElement.checkVisibility() && lines.some(r => r.left < right && r.right > clip.x && r.top < bottom && r.bottom > clip.y)) text += node.data + " ";
				continue;
			}
			const seen = lines.length > 0 && lines.every(r => {
				if (r.left < clip.x || r.top < clip.y || r.right > right || r.bottom > bottom) return false;
				for (const e of document.elementsFromPoint((r.left + r.right) / 2, (r.top + r.bottom) / 2)) {
					if (e === node.parentElement) return true;
					if (getComputedStyle(e).backgroundColor !== "rgba(0, 0, 0, 0)") return false;
				}
				return false;
			});
			if (seen) text += node.data + " ";
		}
		return text;
	}`, map[string]any{"x": clip.X, "y": clip.Y, "width": clip.Width, "height": clip.Height, "cut": cut})
	if err != nil {
		return "", err
	}
	s, _ := text.(string)
	return strings.Join(strings.Fields(s), " "), nil
}

// MissingWords names each of `words` that `shown` doesn't have after the ones before it.
func MissingWords(shown string, words []string) error {
	rest := shown
	var missing []string
	for _, word := range words {
		if _, after, ok := strings.Cut(rest, word); ok {
			rest = after
		} else {
			missing = append(missing, word)
		}
	}
	if missing == nil {
		return nil
	}
	return fmt.Errorf("doesn't show %q, in the order of %q, in: %s", missing, words, shown)
}
