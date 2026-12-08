-- +goose Up
-- The last Slot a Plan Proposal plans, its Cycle's as it was planned: it replaces the
-- Cycle's Plan to there. Until now every Slot it planned was filled, so it was the last
-- it put a Portion in; one with a Deviation is left empty.
ALTER TABLE plan_proposal
    ADD COLUMN last_on   date,
    ADD COLUMN last_kind text CHECK (last_kind IN ('breakfast', 'lunch', 'snack', 'dinner'));

UPDATE plan_proposal pp SET (last_on, last_kind) = (
    SELECT s.eat_on, s.eat_kind FROM (
        SELECT p.eat_on, p.eat_kind FROM prep_session ps JOIN planned_portion p ON p.prep_session_id = ps.id
        WHERE ps.plan_proposal_id = pp.id AND p.eat_on IS NOT NULL
        UNION ALL
        SELECT k.eat_on, k.eat_kind FROM kept_portion k WHERE k.plan_proposal_id = pp.id
        UNION ALL
        SELECT cr.first_on, cr.first_kind FROM cycle_run cr WHERE cr.run_id = pp.run_id
    ) s
    ORDER BY s.eat_on DESC, array_position(ARRAY['breakfast', 'lunch', 'snack', 'dinner'], s.eat_kind) DESC
    LIMIT 1
);

ALTER TABLE plan_proposal ALTER COLUMN last_on SET NOT NULL, ALTER COLUMN last_kind SET NOT NULL;

-- +goose Down
ALTER TABLE plan_proposal DROP COLUMN last_kind, DROP COLUMN last_on;
