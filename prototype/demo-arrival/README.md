# PROTOTYPE: what a visitor sees first in the demo

Throwaway, never merged. Answers https://github.com/simopzz/dandori/issues/689.

Run `prototype/demo-arrival/run.sh`, then open http://127.0.0.1:8096/prototype/arrive?variant=C
(`&lang=it` for Italian). No Run costs money: a script stands in for Claude.

- `panel.html`: the guide that was chosen, with its words in English and Italian.
- `first-round.html`: the three first variants, Board, Doorstep and Guide. To see them, copy it over `panel.html`.
- `shots/`: the app before, and with the fixes tried here.

The app's own screens are changed too, roughly, to try the fixes: the Cycle page, the Plan
Proposal and the Run's page. The dev panel's place holds the guide, `/prototype/arrive` puts
every kitchen back, and the scripted planner handles only that Friday's Meal Out.
