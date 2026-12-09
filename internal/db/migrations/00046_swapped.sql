-- +goose Up
-- A Slot swapped after the fact ate something else: one Portion, or Stock Items eaten as
-- they are, never both. It keeps the values of what it ate as it was logged, as a Meal
-- Out keeps its own, and the Portion it ate, picked once the kitchen is held.
ALTER TABLE deviation
    ADD UNIQUE (user_id, id),
    ADD COLUMN swap_portion_id bigint,
    -- Deferred, so deleting a User, which cascades in no set order, can finish.
    ADD FOREIGN KEY (user_id, swap_portion_id) REFERENCES portion (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    DROP CONSTRAINT exception_kind_check,
    ADD CONSTRAINT deviation_kind_check CHECK (kind IN ('meal_out', 'skipped', 'swapped')),
    DROP CONSTRAINT exception_check,
    ADD CONSTRAINT deviation_values_check CHECK (CASE kind
        WHEN 'skipped' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0 AND swap_portion_id IS NULL
        ELSE num_nulls(kcal, protein, carbs, fat) = 0
    END);

GRANT UPDATE (swap_portion_id) ON deviation TO authenticated;

-- The Stock Items a swap ate as they are, in the order listed: each Ingredient's name and
-- unit as they were, so the swap still reads once the Ingredient is deleted.
CREATE TABLE deviation_stock_item (
    user_id       uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    deviation_id  bigint NOT NULL,
    position      integer NOT NULL,
    ingredient_id bigint,
    name          text NOT NULL CHECK (name <> ''),
    unit          text NOT NULL,
    quantity      numeric(8, 1) NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (deviation_id, position),
    FOREIGN KEY (user_id, deviation_id) REFERENCES deviation (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (user_id, ingredient_id) REFERENCES ingredient (user_id, id) ON DELETE SET NULL (ingredient_id)
);

CREATE INDEX ON deviation_stock_item (user_id, ingredient_id);

ALTER TABLE deviation_stock_item ENABLE ROW LEVEL SECURITY;

GRANT SELECT, INSERT ON deviation_stock_item TO authenticated;

CREATE POLICY own_rows ON deviation_stock_item
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A swap reports eaten what it ate: a Portion, or some of a Stock Item, with the
-- Deviation in cause_ref; removing it undoes either.
ALTER TABLE movement
    DROP CONSTRAINT movement_assumed_check,
    ADD CONSTRAINT movement_assumed_check CHECK (
        assumed = (cause_kind IN ('delivered', 'used_up', 'prepared', 'thawed') OR cause_kind = 'eaten' AND cause_ref IS NULL)
        AND CASE cause_kind
            WHEN 'used_up' THEN ingredient_id IS NOT NULL AND change < 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'prepared' THEN ingredient_id IS NULL AND change > 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'eaten' THEN slot_on IS NOT NULL AND CASE
                WHEN cause_ref IS NULL THEN ingredient_id IS NULL AND change = -1
                ELSE ingredient_id IS NOT NULL AND change < 0 OR ingredient_id IS NULL AND change = -1
            END
            WHEN 'thawed' THEN storage_location = 'freezer' AND moved_to = 'fridge' AND slot_on IS NOT NULL
                AND (ingredient_id IS NULL) = (cause_ref IS NULL)
            WHEN 'not_eaten' THEN ingredient_id IS NULL AND change IN (0, 1) AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'undone' THEN cause_ref IS NOT NULL AND slot_on IS NOT NULL
                AND (ingredient_id IS NOT NULL AND change > 0 OR ingredient_id IS NULL AND change IN (-1, 0, 1))
            ELSE slot_on IS NULL AND cause_ref IS NULL
        END
    );

-- +goose Down
DELETE FROM movement_portion WHERE movement_id IN (
    SELECT id FROM movement WHERE cause_kind = 'eaten' AND NOT assumed OR cause_kind = 'undone' AND (ingredient_id IS NOT NULL OR change = 1)
);
DELETE FROM movement WHERE cause_kind = 'eaten' AND NOT assumed OR cause_kind = 'undone' AND (ingredient_id IS NOT NULL OR change = 1);
ALTER TABLE movement
    DROP CONSTRAINT movement_assumed_check,
    ADD CONSTRAINT movement_assumed_check CHECK (
        assumed = (cause_kind IN ('delivered', 'used_up', 'prepared', 'eaten', 'thawed'))
        AND CASE cause_kind
            WHEN 'used_up' THEN ingredient_id IS NOT NULL AND change < 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'prepared' THEN ingredient_id IS NULL AND change > 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'eaten' THEN ingredient_id IS NULL AND change = -1 AND cause_ref IS NULL AND slot_on IS NOT NULL
            WHEN 'thawed' THEN storage_location = 'freezer' AND moved_to = 'fridge' AND slot_on IS NOT NULL
                AND (ingredient_id IS NULL) = (cause_ref IS NULL)
            WHEN 'not_eaten' THEN ingredient_id IS NULL AND change IN (0, 1) AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'undone' THEN ingredient_id IS NULL AND change IN (-1, 0) AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            ELSE slot_on IS NULL AND cause_ref IS NULL
        END
    );
DROP TABLE deviation_stock_item;
REVOKE UPDATE (swap_portion_id) ON deviation FROM authenticated;
DELETE FROM deviation WHERE kind = 'swapped';
ALTER TABLE deviation
    DROP CONSTRAINT deviation_values_check,
    ADD CONSTRAINT exception_check CHECK (CASE kind
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0
        ELSE num_nonnulls(kcal, protein, carbs, fat, fibre, sugar) = 0
    END),
    DROP CONSTRAINT deviation_kind_check,
    ADD CONSTRAINT exception_kind_check CHECK (kind IN ('meal_out', 'skipped')),
    DROP COLUMN swap_portion_id,
    DROP CONSTRAINT deviation_user_id_id_key;
