---
version: 1
slug: "internal-runs-web-views-templ"
primary_target: "internal/runs/web_views.templ"
related_targets: ["internal/runs/web_handlers.go"]
---

Scope: the Runs list and a Run's page (internal/runs), #473 under #469. Operate mode, code-led; inherits the Grid world of the shell's brief and DESIGN.md. Approved composition: #469's Run sketch, made more compact.

Audience and task: the User checks what a Run did (did it work, how long, what it made) and, rarely, why it went as it did; on the list, finds a past Run by Recipe or Cycle.

## Direction contract

THESIS: a Run is a conversation between Dandori and the model, read as two fixed columns on the grid, the model on the left and Dandori on the right. Refuses both the chat-app bubble stream (avatars, rounded bubbles, a reply box) and the raw log of identical "The model asks Dandori" lines.

OWN-WORLD: the Grid world unchanged: white ground, ink 2px rules, square flat blocks. The model's messages are flat grid-grey blocks; Dandori's are white boxes in a 2px ink rule, each answer led by its Stamp (DRAFTED, CHECKED, SENT BACK, BREAKS RULES in VOID, STORED). No orange except a going Run's live line (now). System lines (retries, failure, end) are small rows across both columns.

STORY: see at once whether the Run succeeded, how long it took and what it made, each linked; read the exchange in plain words without opening anything; open Details or Technical details only to dig.

FIRST VIEWPORT (Run): eyebrow and the Run's own title (the Cycle's dates or the Recipe); one ruled facts band, STATUS stamp | TOOK | IT MADE (linked); Technical details collapsed under it; then the conversation's column heads (THE MODEL · DANDORI) and its first exchanges; from 1200px "In this Run" sticky on the right.

FORM: catalog world crouwel-grid-specimen (seed:17072593674cbc66); board columns from Split-Flap Concourse for the conversation and the list, stamped states from The Pass. Signature interaction: a going Run appends exchanges live under its column heads, the live line in orange at the foot.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance.

Decisions (2026-12-05): a sent-back answer prints a fixed line per tool in the User's Language, the model-facing reason verbatim under Details; Dandori's opening carries no counts; It made stamps what became of a Plan Proposal (its Recipe Drafts linked while it waits, named after); the Runs list searches the title and what it made, with a kind filter.
