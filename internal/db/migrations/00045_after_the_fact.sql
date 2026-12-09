-- +goose Up
-- A Movement says whether Dandori assumed it or the User reported it. Its cause still
-- decides, until a swapped Slot reports one eaten (#485).
ALTER TABLE movement ADD COLUMN assumed boolean;
UPDATE movement SET assumed = cause_kind IN ('delivered', 'used_up', 'prepared', 'eaten', 'thawed');
ALTER TABLE movement ALTER COLUMN assumed SET NOT NULL;

-- A Deviation logged after the fact holds a Portion assumed eaten again, and its removal
-- undoes that. Both are reported, with the Deviation in cause_ref and its Slot, and
-- change nothing when a Count since stands.
ALTER TABLE movement
    DROP CONSTRAINT movement_cause_kind_check,
    ADD CONSTRAINT movement_cause_kind_check CHECK (
        cause_kind IN ('counted', 'moved', 'staple', 'added', 'delivered', 'used_up', 'prepared', 'eaten', 'thawed', 'not_eaten', 'undone')
    ),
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

-- Whether a Deviation was logged before its Slot passed, whatever it was changed to
-- since: until now each was.
ALTER TABLE deviation ADD COLUMN logged_ahead boolean NOT NULL DEFAULT true;
ALTER TABLE deviation ALTER COLUMN logged_ahead DROP DEFAULT;

-- +goose Down
ALTER TABLE deviation DROP COLUMN logged_ahead;
DELETE FROM movement_portion WHERE movement_id IN (SELECT id FROM movement WHERE cause_kind IN ('not_eaten', 'undone'));
DELETE FROM movement WHERE cause_kind IN ('not_eaten', 'undone');
ALTER TABLE movement
    DROP CONSTRAINT movement_assumed_check,
    ADD CONSTRAINT movement_assumed_check CHECK (
        CASE cause_kind
            WHEN 'used_up' THEN ingredient_id IS NOT NULL AND change < 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'prepared' THEN ingredient_id IS NULL AND change > 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'eaten' THEN ingredient_id IS NULL AND change = -1 AND cause_ref IS NULL AND slot_on IS NOT NULL
            WHEN 'thawed' THEN storage_location = 'freezer' AND moved_to = 'fridge' AND slot_on IS NOT NULL
                AND (ingredient_id IS NULL) = (cause_ref IS NULL)
            ELSE slot_on IS NULL AND cause_ref IS NULL
        END
    ),
    DROP CONSTRAINT movement_cause_kind_check,
    ADD CONSTRAINT movement_cause_kind_check CHECK (
        cause_kind IN ('counted', 'moved', 'staple', 'added', 'delivered', 'used_up', 'prepared', 'eaten', 'thawed')
    ),
    DROP COLUMN assumed;
