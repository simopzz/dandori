-- +goose Up
-- A Movement of an Ingredient carries the unit its change is in, and refers to the
-- Ingredient by that unit too, so the database refuses deleting an Ingredient with
-- Movements or changing its unit (ADR-0006). A Movement of Portions has no unit. Deferred
-- and named, so a User's delete, which cascades in no set order, can finish, and the
-- refusal is picked by its name.
ALTER TABLE ingredient ADD CONSTRAINT ingredient_user_id_id_unit_key UNIQUE (user_id, id, unit);

ALTER TABLE movement ADD COLUMN unit text;
UPDATE movement m SET unit = i.unit FROM ingredient i WHERE i.id = m.ingredient_id;

ALTER TABLE movement
    ADD CONSTRAINT movement_unit_check CHECK ((ingredient_id IS NULL) = (unit IS NULL)),
    DROP CONSTRAINT movement_user_id_ingredient_id_fkey,
    ADD CONSTRAINT movement_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED;

-- +goose Down
ALTER TABLE movement
    DROP CONSTRAINT movement_ingredient_fkey,
    ADD CONSTRAINT movement_user_id_ingredient_id_fkey FOREIGN KEY (user_id, ingredient_id)
        REFERENCES ingredient (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    DROP CONSTRAINT movement_unit_check,
    DROP COLUMN unit;
ALTER TABLE ingredient DROP CONSTRAINT ingredient_user_id_id_unit_key;
