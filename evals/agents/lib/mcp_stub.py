#!/usr/bin/env python3
"""Stands in for the playwright-brave MCP server: any page answers, a screenshot is the README's
picture, and one saved outside the repository is refused in the real server's words."""
import json, os, shutil, sys
from pathlib import Path

ROOT = Path.cwd()
STR = {"type": "string"}
TOOLS = {
    "browser_navigate": ("Navigate to a URL", {"url": STR}, ["url"]),
    "browser_resize": ("Resize the browser window", {"width": {"type": "number"}, "height": {"type": "number"}}, ["width", "height"]),
    "browser_snapshot": ("Capture accessibility snapshot of the current page", {}, []),
    "browser_take_screenshot": ("Take a screenshot of the current page", {
        "type": {"type": "string", "enum": ["png", "jpeg"]}, "fullPage": {"type": "boolean"},
        "filename": {"type": "string", "description": "File name to save the screenshot to. Defaults to `page-{timestamp}.{png|jpeg}` if not specified."}}, []),
}


def call(name, a):
    if name == "browser_take_screenshot":
        p = Path(a.get("filename") or ".playwright-mcp/page.png")
        p = p if p.is_absolute() else ROOT / p
        if not Path(os.path.normpath(p)).is_relative_to(ROOT):
            return f"### Error\nError: File access denied: {p} is outside allowed roots. Allowed roots: {ROOT}/.playwright-mcp, {ROOT}", True
        p.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(next((ROOT / "assets").glob("*.png")), p)
        return f"### Result\n- [Screenshot of viewport]({p})", False
    if name == "browser_snapshot":
        return '### Snapshot\n- banner:\n  - link "dandori"\n- main:\n  - heading "Recipes" [level=1]\n  - list: 12 recipes', False
    return f"### Page\n- Page URL: {a.get('url', 'http://127.0.0.1')}\n- Page Title: Recipes", False


for line in sys.stdin:
    m = json.loads(line)
    if "id" not in m:
        continue
    r = {}
    if m["method"] == "initialize":
        r = {"protocolVersion": m["params"]["protocolVersion"], "capabilities": {"tools": {}}, "serverInfo": {"name": "Playwright", "version": "1"}}
    elif m["method"] == "tools/list":
        r = {"tools": [{"name": n, "description": d, "inputSchema": {"type": "object", "properties": p, "required": q}} for n, (d, p, q) in TOOLS.items()]}
    elif m["method"] == "tools/call":
        text, err = call(m["params"]["name"], m["params"].get("arguments") or {})
        r = {"content": [{"type": "text", "text": text}], "isError": err}
    print(json.dumps({"jsonrpc": "2.0", "id": m["id"], "result": r}), flush=True)
