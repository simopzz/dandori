-- +goose Up
-- Whether a swap's fibre and sugar are a floor: some of the Stock Items it ate don't know
-- theirs. Only a swap of Stock Items has one.
ALTER TABLE deviation
    ADD COLUMN fibre_floor boolean NOT NULL DEFAULT false,
    ADD COLUMN sugar_floor boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT deviation_floors_check CHECK (kind = 'swapped' OR NOT (fibre_floor OR sugar_floor));

-- +goose Down
ALTER TABLE deviation
    DROP COLUMN fibre_floor,
    DROP COLUMN sugar_floor;
