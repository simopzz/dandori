-- +goose Up
-- Named, so recipes picks the refusal of a Recipe's delete by the name of the foreign key
-- the commit violates. It is already deferred and refuses the delete.
ALTER TABLE prep_session RENAME CONSTRAINT prep_session_user_id_recipe_id_fkey TO prep_session_recipe_fkey;

-- +goose Down
ALTER TABLE prep_session RENAME CONSTRAINT prep_session_recipe_fkey TO prep_session_user_id_recipe_id_fkey;
