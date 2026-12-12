-- +goose Up
-- A Recipe's line, a Prep Session of an Ingredient, a freezer split and a Grocery Line
-- carry the unit their quantity is in, and refer to the Ingredient by that unit too, as a
-- Movement does (00050), so the database refuses deleting an Ingredient they use or
-- changing its unit. Deferred and named, so a User's delete can finish and ingredients
-- picks the refusal by the name.
ALTER TABLE recipe_ingredient ADD COLUMN unit text;
UPDATE recipe_ingredient r SET unit = i.unit FROM ingredient i WHERE i.id = r.ingredient_id;
ALTER TABLE recipe_ingredient
    ALTER COLUMN unit SET NOT NULL,
    DROP CONSTRAINT recipe_ingredient_ingredient_fkey,
    ADD CONSTRAINT recipe_ingredient_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE prep_session ADD COLUMN unit text;
UPDATE prep_session p SET unit = i.unit FROM ingredient i WHERE i.id = p.ingredient_id;
ALTER TABLE prep_session
    ADD CONSTRAINT prep_session_unit_check CHECK ((ingredient_id IS NULL) = (unit IS NULL)),
    DROP CONSTRAINT prep_session_user_id_ingredient_id_fkey,
    ADD CONSTRAINT prep_session_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE freezer_split ADD COLUMN unit text;
UPDATE freezer_split f SET unit = i.unit FROM ingredient i WHERE i.id = f.ingredient_id;
ALTER TABLE freezer_split
    ALTER COLUMN unit SET NOT NULL,
    DROP CONSTRAINT freezer_split_user_id_ingredient_id_fkey,
    ADD CONSTRAINT freezer_split_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE grocery_line ADD COLUMN unit text;
UPDATE grocery_line g SET unit = i.unit FROM ingredient i WHERE i.id = g.ingredient_id;
ALTER TABLE grocery_line
    ALTER COLUMN unit SET NOT NULL,
    DROP CONSTRAINT grocery_line_user_id_ingredient_id_fkey,
    ADD CONSTRAINT grocery_line_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED;

-- Made again last, so at a commit its check runs after the ones above (Postgres runs a
-- row's deferred checks in their triggers' order, which is the order they were made): a
-- Recipe or a Plan using the Ingredient is the refusal the User sees before its Movements.
ALTER TABLE movement
    DROP CONSTRAINT movement_ingredient_fkey,
    ADD CONSTRAINT movement_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED;

-- +goose Down
ALTER TABLE grocery_line
    DROP CONSTRAINT grocery_line_ingredient_fkey,
    ADD CONSTRAINT grocery_line_user_id_ingredient_id_fkey FOREIGN KEY (user_id, ingredient_id)
        REFERENCES ingredient (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    DROP COLUMN unit;
ALTER TABLE freezer_split
    DROP CONSTRAINT freezer_split_ingredient_fkey,
    ADD CONSTRAINT freezer_split_user_id_ingredient_id_fkey FOREIGN KEY (user_id, ingredient_id)
        REFERENCES ingredient (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    DROP COLUMN unit;
ALTER TABLE prep_session
    DROP CONSTRAINT prep_session_ingredient_fkey,
    ADD CONSTRAINT prep_session_user_id_ingredient_id_fkey FOREIGN KEY (user_id, ingredient_id)
        REFERENCES ingredient (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    DROP CONSTRAINT prep_session_unit_check,
    DROP COLUMN unit;
ALTER TABLE recipe_ingredient
    DROP CONSTRAINT recipe_ingredient_ingredient_fkey,
    ADD CONSTRAINT recipe_ingredient_ingredient_fkey FOREIGN KEY (user_id, ingredient_id)
        REFERENCES ingredient (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    DROP COLUMN unit;
