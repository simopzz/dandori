-- +goose Up
-- The seven days before a Plan Proposal's first Slot, which no page shows (#609).
ALTER TABLE plan_proposal DROP COLUMN days_before;

-- +goose Down
ALTER TABLE plan_proposal ADD COLUMN days_before jsonb NOT NULL DEFAULT '[]';
