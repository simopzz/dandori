-- +goose Up
-- Exceptions, each on the Slot of its day and kind, whichever Cycle that falls in: it
-- outlives a Delivery moved or a Cycle dropped. A Meal Out keeps the values it was logged
-- with, fibre and sugar null when unknown. One removed or changed is kept, marked
-- removed: a Slot has at most one standing.
CREATE TABLE exception (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    slot_on    date NOT NULL,
    slot_kind  text NOT NULL CHECK (slot_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    kind       text NOT NULL CHECK (kind IN ('meal_out', 'skipped')),
    kcal       integer CHECK (kcal >= 0),
    protein    integer CHECK (protein >= 0),
    carbs      integer CHECK (carbs >= 0),
    fat        integer CHECK (fat >= 0),
    fibre      integer CHECK (fibre >= 0),
    sugar      integer CHECK (sugar >= 0),
    logged_at  timestamptz NOT NULL,
    removed_at timestamptz,
    CHECK (CASE kind
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0
        ELSE num_nonnulls(kcal, protein, carbs, fat, fibre, sugar) = 0
    END)
);

CREATE UNIQUE INDEX exception_standing ON exception (user_id, slot_on, slot_kind) WHERE removed_at IS NULL;

ALTER TABLE exception ENABLE ROW LEVEL SECURITY;

GRANT SELECT, INSERT, UPDATE (removed_at) ON exception TO authenticated;

CREATE POLICY own_rows ON exception
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- +goose Down
DROP TABLE exception;
