-- +goose Up
-- The names of the Recipe Drafts a Plan Proposal prepares, in the order stored, which
-- its Run's page names once the Plan Proposal is decided and the drafts are gone.
ALTER TABLE plan_proposal ADD COLUMN recipe_draft_names text[] NOT NULL DEFAULT '{}';

UPDATE plan_proposal pp SET recipe_draft_names = d.names
FROM (
    SELECT plan_proposal_id, array_agg(document->>'name' ORDER BY id) AS names
    FROM proposal_recipe_draft GROUP BY plan_proposal_id) d
WHERE d.plan_proposal_id = pp.id;

-- +goose Down
ALTER TABLE plan_proposal DROP COLUMN recipe_draft_names;
