-- +goose Up
-- Since when a Cycle's Plan needs a new Plan Proposal: what it counted on carrying over
-- changed then. Null while it doesn't; a Plan Proposal of the Cycle approved, whose Run
-- started since, clears it.
ALTER TABLE cycle ADD COLUMN needs_proposal_since timestamptz;
GRANT UPDATE (needs_proposal_since) ON cycle TO authenticated;

-- +goose Down
REVOKE UPDATE (needs_proposal_since) ON cycle FROM authenticated;
ALTER TABLE cycle DROP COLUMN needs_proposal_since;
