-- +goose Up
-- A Prep Session logged not prepared is a Deviation of that Prep Session, on no Slot: it
-- has no values, and a Prep Session has at most one standing.
ALTER TABLE deviation
    ADD COLUMN prep_session_id bigint,
    -- Deferred, so deleting a User, which cascades in no set order, can finish.
    ADD FOREIGN KEY (user_id, prep_session_id) REFERENCES prep_session (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    DROP CONSTRAINT deviation_kind_check,
    ADD CONSTRAINT deviation_kind_check CHECK (kind IN ('meal_out', 'skipped', 'swapped', 'discarded', 'not_prepared')),
    DROP CONSTRAINT deviation_slot_check,
    ADD CONSTRAINT deviation_slot_check CHECK (
        (kind IN ('discarded', 'not_prepared')) = (slot_on IS NULL) AND (slot_on IS NULL) = (slot_kind IS NULL)
        AND (kind = 'not_prepared') = (prep_session_id IS NOT NULL)
    ),
    DROP CONSTRAINT deviation_values_check,
    ADD CONSTRAINT deviation_values_check CHECK (CASE kind
        WHEN 'skipped' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'discarded' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'not_prepared' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0 AND swap_portion_id IS NULL
        ELSE num_nulls(kcal, protein, carbs, fat) = 0
    END);

CREATE UNIQUE INDEX deviation_not_prepared_standing ON deviation (user_id, prep_session_id) WHERE removed_at IS NULL;

-- Not prepared gives back, at the Prep Session's Slot and with the Deviation in cause_ref,
-- what it used up of a Stock Item, and takes away each of its Portions, or changes nothing
-- where a Count since stands; its removal undoes either, a Stock Item's taken again.
ALTER TABLE movement
    DROP CONSTRAINT movement_cause_kind_check,
    ADD CONSTRAINT movement_cause_kind_check CHECK (
        cause_kind IN ('counted', 'moved', 'staple', 'added', 'delivered', 'used_up', 'prepared', 'eaten', 'thawed', 'not_eaten', 'undone', 'discarded', 'not_prepared')
    ),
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
            WHEN 'discarded' THEN ingredient_id IS NULL AND change < 0 AND cause_ref IS NOT NULL AND slot_on IS NULL
            WHEN 'not_prepared' THEN cause_ref IS NOT NULL AND slot_on IS NOT NULL
                AND (ingredient_id IS NOT NULL AND change > 0 OR ingredient_id IS NULL AND change IN (-1, 0))
            WHEN 'undone' THEN cause_ref IS NOT NULL AND CASE
                WHEN slot_on IS NULL THEN ingredient_id IS NULL AND change >= 0
                ELSE ingredient_id IS NOT NULL AND change <> 0 OR ingredient_id IS NULL AND change IN (-1, 0, 1)
            END
            ELSE slot_on IS NULL AND cause_ref IS NULL
        END
    );

-- +goose Down
DELETE FROM movement_portion WHERE movement_id IN (
    SELECT m.id FROM movement m JOIN deviation d ON d.id = m.cause_ref AND NOT m.assumed WHERE d.kind = 'not_prepared'
);
DELETE FROM movement m USING deviation d WHERE d.id = m.cause_ref AND NOT m.assumed AND d.kind = 'not_prepared';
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
            WHEN 'discarded' THEN ingredient_id IS NULL AND change < 0 AND cause_ref IS NOT NULL AND slot_on IS NULL
            WHEN 'undone' THEN cause_ref IS NOT NULL AND CASE
                WHEN slot_on IS NULL THEN ingredient_id IS NULL AND change >= 0
                ELSE ingredient_id IS NOT NULL AND change > 0 OR ingredient_id IS NULL AND change IN (-1, 0, 1)
            END
            ELSE slot_on IS NULL AND cause_ref IS NULL
        END
    ),
    DROP CONSTRAINT movement_cause_kind_check,
    ADD CONSTRAINT movement_cause_kind_check CHECK (
        cause_kind IN ('counted', 'moved', 'staple', 'added', 'delivered', 'used_up', 'prepared', 'eaten', 'thawed', 'not_eaten', 'undone', 'discarded')
    );
DROP INDEX deviation_not_prepared_standing;
DELETE FROM deviation WHERE kind = 'not_prepared';
ALTER TABLE deviation
    DROP CONSTRAINT deviation_values_check,
    ADD CONSTRAINT deviation_values_check CHECK (CASE kind
        WHEN 'skipped' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'discarded' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0 AND swap_portion_id IS NULL
        ELSE num_nulls(kcal, protein, carbs, fat) = 0
    END),
    DROP CONSTRAINT deviation_slot_check,
    ADD CONSTRAINT deviation_slot_check CHECK ((kind = 'discarded') = (slot_on IS NULL) AND (slot_on IS NULL) = (slot_kind IS NULL)),
    DROP CONSTRAINT deviation_kind_check,
    ADD CONSTRAINT deviation_kind_check CHECK (kind IN ('meal_out', 'skipped', 'swapped', 'discarded')),
    DROP COLUMN prep_session_id;
