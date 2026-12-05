-- +goose Up
-- What became of the Recipe Draft each parse Run left, once the User checked it and it was
-- deleted, so the Run still names it: the name it was added or discarded under, whether it
-- was added, and the Recipe it was added as, none once that Recipe is deleted.
CREATE TABLE checked_recipe_draft (
    run_id    bigint PRIMARY KEY,
    user_id   uuid NOT NULL DEFAULT current_user_id(),
    name      text NOT NULL,
    added     boolean NOT NULL,
    recipe_id bigint REFERENCES recipe (id) ON DELETE SET NULL,
    CHECK (added OR recipe_id IS NULL),
    FOREIGN KEY (user_id, run_id) REFERENCES run (user_id, id) ON DELETE CASCADE
);

ALTER TABLE checked_recipe_draft ENABLE ROW LEVEL SECURITY;

GRANT SELECT, INSERT ON checked_recipe_draft TO authenticated;

CREATE POLICY own_rows ON checked_recipe_draft
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- +goose Down
DROP TABLE checked_recipe_draft;
