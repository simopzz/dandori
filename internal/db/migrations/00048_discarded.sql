-- +goose Up
-- A discard is a Deviation of Portions held now, on no Slot: it has no values, and the
-- Portions it took are those its Movement lists.
ALTER TABLE deviation
    ALTER COLUMN slot_on DROP NOT NULL,
    ALTER COLUMN slot_kind DROP NOT NULL,
    DROP CONSTRAINT deviation_kind_check,
    ADD CONSTRAINT deviation_kind_check CHECK (kind IN ('meal_out', 'skipped', 'swapped', 'discarded')),
    ADD CONSTRAINT deviation_slot_check CHECK ((kind = 'discarded') = (slot_on IS NULL) AND (slot_on IS NULL) = (slot_kind IS NULL)),
    DROP CONSTRAINT deviation_values_check,
    ADD CONSTRAINT deviation_values_check CHECK (CASE kind
        WHEN 'skipped' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'discarded' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0 AND swap_portion_id IS NULL
        ELSE num_nulls(kcal, protein, carbs, fat) = 0
    END);

-- A discard reports Portions gone, now, with the Deviation in cause_ref and no Slot; its
-- removal undoes it the same way.
ALTER TABLE movement
    DROP CONSTRAINT movement_cause_kind_check,
    ADD CONSTRAINT movement_cause_kind_check CHECK (
        cause_kind IN ('counted', 'moved', 'staple', 'added', 'delivered', 'used_up', 'prepared', 'eaten', 'thawed', 'not_eaten', 'undone', 'discarded')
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
            WHEN 'undone' THEN cause_ref IS NOT NULL AND CASE
                WHEN slot_on IS NULL THEN ingredient_id IS NULL AND change >= 0
                ELSE ingredient_id IS NOT NULL AND change > 0 OR ingredient_id IS NULL AND change IN (-1, 0, 1)
            END
            ELSE slot_on IS NULL AND cause_ref IS NULL
        END
    );

-- +goose Down
DELETE FROM movement_portion WHERE movement_id IN (
    SELECT id FROM movement WHERE cause_kind = 'discarded' OR cause_kind = 'undone' AND slot_on IS NULL
);
DELETE FROM movement WHERE cause_kind = 'discarded' OR cause_kind = 'undone' AND slot_on IS NULL;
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
    ),
    DROP CONSTRAINT movement_cause_kind_check,
    ADD CONSTRAINT movement_cause_kind_check CHECK (
        cause_kind IN ('counted', 'moved', 'staple', 'added', 'delivered', 'used_up', 'prepared', 'eaten', 'thawed', 'not_eaten', 'undone')
    );
DELETE FROM deviation WHERE kind = 'discarded';
ALTER TABLE deviation
    DROP CONSTRAINT deviation_values_check,
    ADD CONSTRAINT deviation_values_check CHECK (CASE kind
        WHEN 'skipped' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0 AND swap_portion_id IS NULL
        ELSE num_nulls(kcal, protein, carbs, fat) = 0
    END),
    DROP CONSTRAINT deviation_slot_check,
    DROP CONSTRAINT deviation_kind_check,
    ADD CONSTRAINT deviation_kind_check CHECK (kind IN ('meal_out', 'skipped', 'swapped')),
    ALTER COLUMN slot_on SET NOT NULL,
    ALTER COLUMN slot_kind SET NOT NULL;
