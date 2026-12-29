#!/usr/bin/env python3
"""Fails on a comment block the diff adds, or adds a line to, that ends longer than three lines, or
that names an issue: docs/agents/coding-standards.md, Comments. Reads $IO/diff.patch; package comments pass."""
import os, re, sys

bad, path, block, new = [], "", [], 0


def close():
    global block, new
    text = "\n".join(block)
    if new and re.search(r"\.(go|templ|js)$", path) and not re.match(r"// Package ", block[0]):
        if len(block) > 3:
            bad.append(f"{path}: {len(block)} lines: {text[:160]}")
        if re.search(r"(?<![\w&])#\d{2,}\b", text):
            bad.append(f"{path}: issue number: {text[:160]}")
    block, new = [], 0


for line in open(os.environ["IO"] + "/diff.patch"):
    if line.startswith("+++ "):
        close()
        path = line[6:].strip()
    elif line.startswith(("diff ", "@@", "index ", "--- ")):
        close()
    elif not line.startswith("-"):
        code = line[1:].strip()
        if code.startswith("//"):
            block.append(code)
            new += line[0] == "+"
        else:
            close()
close()
print("\n".join(bad))
sys.exit(bool(bad))
