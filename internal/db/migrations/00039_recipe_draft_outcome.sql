-- +goose Up
-- What became of the Recipe Draft a parse Run left, once the User added or discarded it
-- and it was deleted, so the Run still names it: the outcome, the name it was added or
-- discarded under, and the Recipe it was added as, none once that Recipe is deleted.
CREATE TABLE recipe_draft_outcome (
    run_id    bigint PRIMARY KEY,
    user_id   uuid NOT NULL DEFAULT current_user_id(),
    outcome   text NOT NULL CHECK (outcome IN ('added', 'discarded')),
    name      text NOT NULL,
    recipe_id bigint REFERENCES recipe (id) ON DELETE SET NULL,
    CHECK (outcome = 'added' OR recipe_id IS NULL),
    FOREIGN KEY (user_id, run_id) REFERENCES run (user_id, id) ON DELETE CASCADE
);

ALTER TABLE recipe_draft_outcome ENABLE ROW LEVEL SECURITY;

GRANT SELECT, INSERT ON recipe_draft_outcome TO authenticated;

CREATE POLICY own_rows ON recipe_draft_outcome
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- +goose Down
DROP TABLE recipe_draft_outcome;
