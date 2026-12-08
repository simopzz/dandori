-- +goose Up
-- The Cycle whose Plan relied on a Deviation as it was logged, or on its removal as it
-- was removed: it awaits a Plan Proposal of that Cycle until one whose Run started since
-- is approved. Null otherwise, and once the Cycle is dropped.
ALTER TABLE deviation ADD COLUMN awaits_cycle_id bigint;
ALTER TABLE deviation ADD FOREIGN KEY (user_id, awaits_cycle_id) REFERENCES cycle (user_id, id) ON DELETE SET NULL (awaits_cycle_id);
CREATE INDEX deviation_awaits ON deviation (user_id, awaits_cycle_id) WHERE awaits_cycle_id IS NOT NULL;
GRANT UPDATE (awaits_cycle_id) ON deviation TO authenticated;

-- +goose Down
REVOKE UPDATE (awaits_cycle_id) ON deviation FROM authenticated;
ALTER TABLE deviation DROP COLUMN awaits_cycle_id;
