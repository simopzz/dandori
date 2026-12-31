-- +goose Up
-- The schema as the 52 migrations before this one left it (#540). New ones start at 00002.
CREATE EXTENSION IF NOT EXISTS vector;

-- Users share nothing (ADR-0015), and row-level security enforces it: each User's queries
-- run as Supabase's authenticated role, with the User's id as the sub of
-- request.jwt.claims, the setting Supabase's auth.uid() reads too (db.AsUser). Supabase
-- has the role; a plain Postgres, such as the tests', gets it here. Roles belong to the
-- whole server, so two databases migrated at once can both create it: the second then fails
-- with unique_violation.
-- +goose StatementBegin
DO $$
BEGIN
    CREATE ROLE authenticated NOLOGIN NOINHERIT;
EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO authenticated;

-- current_user_id is the signed-in User, or null outside db.AsUser. Every owned table's
-- policy compares its user_id with it.
CREATE FUNCTION current_user_id() RETURNS uuid
LANGUAGE sql STABLE
AS $$ SELECT (nullif(current_setting('request.jwt.claims', true), '')::jsonb ->> 'sub')::uuid $$;

GRANT EXECUTE ON FUNCTION current_user_id() TO authenticated;

-- A User, created at their first sign-in. id is their Supabase Auth id.
CREATE TABLE "user" (
    id         uuid PRIMARY KEY,
    email      text NOT NULL,
    created_at timestamptz NOT NULL
);

-- An owned table follows this pattern: a user_id defaulting to current_user_id(), and a
-- policy letting each User see and write only their own rows. The "user" table owns
-- itself, by its id.
--
-- Deleting a User cascades to every table in no set order, so a foreign key that refuses a
-- delete is deferred: the User's delete can finish, and any other is refused at commit.
ALTER TABLE "user" ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE ON "user" TO authenticated;
CREATE POLICY own_rows ON "user"
    USING (id = (SELECT current_user_id()))
    WITH CHECK (id = (SELECT current_user_id()));

-- A User's Profile, created when they choose their Language at their first sign-in, so a
-- User without one has yet to choose (ADR-0015).
CREATE TABLE profile (
    user_id          uuid PRIMARY KEY DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    language         text NOT NULL CHECK (language IN ('en', 'it')),
    -- The time of day of each kind of Slot, the same every day, in the order of a day. They
    -- are null until the User sets them, all four at once: until then Dandori's defaults
    -- apply, which live in the code (domain.DefaultSlotTimes), not here.
    breakfast_at     time,
    lunch_at         time,
    snack_at         time,
    dinner_at        time,
    -- The daily Targets: calories, and grams of protein and fibre as floors and of sugar as
    -- a ceiling. They are null until the User sets them, all four at once, and planning
    -- needs them. The calorie tolerance is a percent either side.
    target_kcal      integer CHECK (target_kcal > 0),
    target_protein   integer CHECK (target_protein > 0),
    target_fibre     integer CHECK (target_fibre > 0),
    target_sugar     integer CHECK (target_sugar > 0),
    kcal_tolerance   integer NOT NULL DEFAULT 5 CHECK (kcal_tolerance BETWEEN 1 AND 20),
    -- The Meal Out estimate: what a Meal Out counts unless its Deviation gives its own,
    -- calories and grams of the rest. Fibre and sugar are null when unknown, never 0.
    meal_out_kcal    integer NOT NULL DEFAULT 1000 CHECK (meal_out_kcal >= 0),
    meal_out_protein integer NOT NULL DEFAULT 35 CHECK (meal_out_protein >= 0),
    meal_out_carbs   integer NOT NULL DEFAULT 110 CHECK (meal_out_carbs >= 0),
    meal_out_fat     integer NOT NULL DEFAULT 45 CHECK (meal_out_fat >= 0),
    meal_out_fibre   integer DEFAULT 6 CHECK (meal_out_fibre >= 0),
    meal_out_sugar   integer DEFAULT 12 CHECK (meal_out_sugar >= 0),
    -- The foods the User never eats and those they are allergic to, each normalised and in
    -- their Language; and their lasting wishes for how their meals are planned.
    exclusions       text[] NOT NULL DEFAULT '{}',
    allergies        text[] NOT NULL DEFAULT '{}',
    planning_brief   text NOT NULL DEFAULT '',
    -- The kinds of appliance the User owns (ADR-0020, domain.ApplianceKinds), each the key
    -- of their note on its model, "" without one.
    appliances       jsonb NOT NULL DEFAULT '{"hob": "", "oven": ""}'
        CHECK (jsonb_typeof(appliances) = 'object' AND appliances - ARRAY[
            'oven', 'hob', 'microwave', 'air_fryer', 'pressure_cooker', 'slow_cooker',
            'blender', 'food_processor', 'stand_mixer', 'grill', 'toaster', 'steamer'
        ] = '{}'),
    -- A change of the times of day takes effect from the next day, times_from, so that a
    -- Slot of the day it is saved on keeps its time. Until then the times in force are the
    -- was_ ones: null as the times are while the defaults apply. times_from is null when
    -- there's no change to wait for.
    was_breakfast_at time,
    was_lunch_at     time,
    was_snack_at     time,
    was_dinner_at    time,
    times_from       date,
    CHECK (num_nulls(breakfast_at, lunch_at, snack_at, dinner_at) IN (0, 4)),
    CHECK (breakfast_at < lunch_at AND lunch_at < snack_at AND snack_at < dinner_at),
    CHECK (num_nulls(target_kcal, target_protein, target_fibre, target_sugar) IN (0, 4)),
    CHECK (num_nulls(was_breakfast_at, was_lunch_at, was_snack_at, was_dinner_at) IN (0, 4)),
    CHECK (was_breakfast_at < was_lunch_at AND was_lunch_at < was_snack_at AND was_snack_at < was_dinner_at)
);

ALTER TABLE profile ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE ON profile TO authenticated;
CREATE POLICY own_rows ON profile
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- How far each User's kitchen has been brought up to now (ADR-0013): up_to is the moment
-- the step last brought it to, on a request or a beat, and beaten_at the scheduler's last
-- beat for them, which Today shows. Neither moves back, so the step run again for a moment
-- it has reached changes nothing.
CREATE TABLE kitchen (
    user_id   uuid PRIMARY KEY DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    up_to     timestamptz NOT NULL,
    beaten_at timestamptz
);

ALTER TABLE kitchen ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE ON kitchen TO authenticated;
CREATE POLICY own_rows ON kitchen
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- When each User last opened Today, which lists what Dandori assumed since the visit
-- before, and at least all it assumed that day.
CREATE TABLE today_visit (
    user_id    uuid PRIMARY KEY DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    visited_at timestamptz NOT NULL
);

ALTER TABLE today_visit ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE ON today_visit TO authenticated;
CREATE POLICY own_rows ON today_visit
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A User's Ingredients. name is as the User typed it, and normalised_name the key that
-- identifies the food (domain.NormaliseIngredientName), one per User. The nutritional
-- values are per 100 g, per 100 ml or per piece, as unit says; fibre and sugar are null
-- when unknown, which is never 0.
--
-- What uses an Ingredient (a Recipe's line, a Prep Session, a freezer split, a Grocery
-- Line, a Movement) carries the unit its quantity is in and refers to the Ingredient by
-- that unit too, so the database refuses deleting one in use or changing its unit
-- (ADR-0006). Those keys are named, so ingredients picks the refusal by the name.
CREATE TABLE ingredient (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    name             text NOT NULL CHECK (name <> ''),
    normalised_name  text NOT NULL CHECK (normalised_name <> ''),
    unit             text NOT NULL CHECK (unit IN ('g', 'ml', 'piece')),
    kcal             numeric(5, 1) NOT NULL CHECK (kcal >= 0),
    protein          numeric(5, 1) NOT NULL CHECK (protein >= 0),
    carbs            numeric(5, 1) NOT NULL CHECK (carbs >= 0),
    fat              numeric(5, 1) NOT NULL CHECK (fat >= 0),
    fibre            numeric(5, 1) CHECK (fibre >= 0),
    sugar            numeric(5, 1) CHECK (sugar >= 0),
    storage_location text NOT NULL CHECK (storage_location IN ('pantry', 'fridge', 'freezer')),
    staple           boolean NOT NULL,
    -- Whether freezer stock is used without thawing: null until the User says, and for an
    -- Ingredient kept elsewhere.
    use_from_frozen  boolean,
    CONSTRAINT ingredient_use_from_frozen_location CHECK (use_from_frozen IS NULL OR storage_location = 'freezer'),
    UNIQUE (user_id, normalised_name),
    UNIQUE (user_id, id),
    UNIQUE (user_id, id, unit)
);

ALTER TABLE ingredient ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE, DELETE ON ingredient TO authenticated;
CREATE POLICY own_rows ON ingredient
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A User's Recipes. name is as the User typed it, and normalised_name the key no two of
-- theirs share (domain.NormaliseRecipeName). appliances are kinds from a fixed list
-- (ADR-0020, domain.ApplianceKinds).
CREATE TABLE recipe (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    name            text NOT NULL CHECK (name <> ''),
    normalised_name text NOT NULL CHECK (normalised_name <> ''),
    portions        integer NOT NULL CHECK (portions >= 1),
    active_minutes  integer NOT NULL CHECK (active_minutes >= 0),
    total_minutes   integer NOT NULL CHECK (total_minutes > 0),
    slot_kinds      text[] NOT NULL CHECK (cardinality(slot_kinds) > 0 AND slot_kinds <@ ARRAY['breakfast', 'lunch', 'snack', 'dinner']),
    appliances      text[] NOT NULL CHECK (appliances <@ ARRAY[
        'oven', 'hob', 'microwave', 'air_fryer', 'pressure_cooker', 'slow_cooker',
        'blender', 'food_processor', 'stand_mixer', 'grill', 'toaster', 'steamer'
    ]),
    steps           text[] NOT NULL,
    CHECK (active_minutes <= total_minutes),
    UNIQUE (user_id, normalised_name),
    UNIQUE (user_id, id)
);

ALTER TABLE recipe ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE, DELETE ON recipe TO authenticated;
CREATE POLICY own_rows ON recipe
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A Recipe's Ingredients, each once. An edit of the Recipe replaces them.
CREATE TABLE recipe_ingredient (
    recipe_id     bigint NOT NULL REFERENCES recipe (id) ON DELETE CASCADE,
    position      integer NOT NULL,
    user_id       uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    ingredient_id bigint NOT NULL,
    quantity      numeric(8, 1) NOT NULL CHECK (quantity > 0),
    unit          text NOT NULL,
    PRIMARY KEY (recipe_id, position),
    UNIQUE (recipe_id, ingredient_id),
    CONSTRAINT recipe_ingredient_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED
);

CREATE INDEX ON recipe_ingredient (ingredient_id);

ALTER TABLE recipe_ingredient ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, DELETE ON recipe_ingredient TO authenticated;
CREATE POLICY own_rows ON recipe_ingredient
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A User's Runs. asked is what the Run was asked, such as the pasted recipe text. cause is
-- what cancelled it when the User didn't, as a document its kind's page tells: the Delivery
-- that closed a planning Run's Cycle, the Cycle dropped, or a change the User reported. It
-- is null when the User cancelled it, and while it isn't cancelled.
CREATE TABLE run (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    kind       text NOT NULL,
    status     text NOT NULL DEFAULT 'going' CHECK (status IN ('going', 'succeeded', 'failed', 'cancelled')),
    asked      text NOT NULL,
    started_at timestamptz NOT NULL,
    ended_at   timestamptz,
    cause      jsonb,
    UNIQUE (user_id, id)
);

ALTER TABLE run ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE ON run TO authenticated;
CREATE POLICY own_rows ON run
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A Run's Trace. A Trace Event is a kind and its data, never fixed prose: pages tell each
-- kind in the User's Language, and keep what the model and its tools said verbatim.
CREATE TABLE trace_event (
    run_id  bigint NOT NULL,
    seq     integer NOT NULL,
    user_id uuid NOT NULL DEFAULT current_user_id(),
    at      timestamptz NOT NULL,
    kind    text NOT NULL,
    data    jsonb NOT NULL,
    PRIMARY KEY (run_id, seq),
    FOREIGN KEY (user_id, run_id) REFERENCES run (user_id, id) ON DELETE CASCADE
);

ALTER TABLE trace_event ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON trace_event TO authenticated;
CREATE POLICY own_rows ON trace_event
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A User's Recipe Drafts: the parsed Recipe as a document, its Ingredients by name and
-- proposed values, never linked to the Ingredients they may turn out to be. Accepting or
-- discarding one deletes it.
CREATE TABLE recipe_draft (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id  uuid NOT NULL DEFAULT current_user_id(),
    run_id   bigint NOT NULL UNIQUE,
    document jsonb NOT NULL,
    FOREIGN KEY (user_id, run_id) REFERENCES run (user_id, id) ON DELETE CASCADE
);

ALTER TABLE recipe_draft ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, UPDATE, DELETE ON recipe_draft TO authenticated;
CREATE POLICY own_rows ON recipe_draft
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- What became of the Recipe Draft a parse Run left, once the User added or discarded it
-- and it was deleted, so the Run still names it: the outcome, the name it was added or
-- discarded under, and the Recipe it was added as, none once that Recipe is deleted.
CREATE TABLE recipe_draft_outcome (
    run_id    bigint PRIMARY KEY,
    user_id   uuid NOT NULL DEFAULT current_user_id(),
    outcome   text NOT NULL CHECK (outcome IN ('added', 'discarded')),
    name      text NOT NULL,
    recipe_id bigint REFERENCES recipe (id) ON DELETE SET NULL,
    CHECK (outcome = 'added' OR recipe_id IS NULL),
    FOREIGN KEY (user_id, run_id) REFERENCES run (user_id, id) ON DELETE CASCADE
);

ALTER TABLE recipe_draft_outcome ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON recipe_draft_outcome TO authenticated;
CREATE POLICY own_rows ON recipe_draft_outcome
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A User's Cycles, each with its Delivery's date and time window on that day, and its end
-- date. Whether one is upcoming, current or closed follows from the clock and the
-- Deliveries after it (domain.CycleStatuses), so it isn't stored; a dropped Cycle is
-- deleted.
CREATE TABLE cycle (
    id                   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id              uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    delivery_on          date NOT NULL,
    window_from          time NOT NULL,
    window_to            time NOT NULL CHECK (window_to > window_from),
    ends_on              date NOT NULL CHECK (ends_on > delivery_on AND ends_on <= delivery_on + 14),
    -- When the User marked the Delivery ordered, having checked out: null while it is
    -- tentative.
    ordered_at           timestamptz,
    -- When the Delivery was put away, once its window ended: null until it is. One put away
    -- with ordered_at null was never marked ordered.
    put_away_at          timestamptz,
    -- Since when the Cycle's Plan needs a new Plan Proposal: what it counted on carrying
    -- over changed then. Null while it doesn't; a Plan Proposal of the Cycle approved, whose
    -- Run started since, clears it.
    needs_proposal_since timestamptz,
    UNIQUE (user_id, id)
);

CREATE INDEX ON cycle (user_id, delivery_on);

ALTER TABLE cycle ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, DELETE ON cycle TO authenticated;
GRANT UPDATE (ordered_at, put_away_at, needs_proposal_since) ON cycle TO authenticated;
CREATE POLICY own_rows ON cycle
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- The Cycle a planning Run plans, and the Slot it plans from: one row beside the Run's own
-- in run, which knows nothing of Cycles. The Slot is a day and a kind, never a time, so a
-- changed Slot time moves it. It commits with its Run (runs.Engine.Start's link), so no
-- planning Run is attached to no Cycle.
CREATE TABLE cycle_run (
    run_id     bigint PRIMARY KEY,
    user_id    uuid NOT NULL DEFAULT current_user_id(),
    cycle_id   bigint NOT NULL,
    first_on   date NOT NULL,
    first_kind text NOT NULL CHECK (first_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    UNIQUE (user_id, run_id),
    FOREIGN KEY (user_id, run_id) REFERENCES run (user_id, id) ON DELETE CASCADE,
    FOREIGN KEY (user_id, cycle_id) REFERENCES cycle (user_id, id) ON DELETE CASCADE
);

CREATE INDEX ON cycle_run (user_id, cycle_id);

ALTER TABLE cycle_run ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON cycle_run TO authenticated;
CREATE POLICY own_rows ON cycle_run
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- The Plan Proposal a planning Run stored, with the planner's summary. At most one of a
-- User's is pending.
CREATE TABLE plan_proposal (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id            uuid NOT NULL DEFAULT current_user_id(),
    run_id             bigint NOT NULL UNIQUE,
    status             text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'replaced')),
    summary            text NOT NULL,
    decided_at         timestamptz,
    -- The Targets it aimed at, so changing them later never changes what it shows, and the
    -- soft rules it breaks (ADR-0018), as domain.Targets and domain.Miss.
    targets            jsonb NOT NULL,
    misses             jsonb NOT NULL DEFAULT '[]',
    -- The days it was judged with: the seven before its first Slot and those it plans, as
    -- domain.Day. Its pending page shows them as judged, whatever its Recipes become.
    days_before        jsonb NOT NULL,
    days               jsonb NOT NULL,
    -- What ended it when the User didn't decide on it: the Delivery that closed its Cycle, or
    -- a change the User reported. Null for one pending or decided by the User.
    ended_by           jsonb,
    -- The names of the Recipe Drafts it prepares, in the order stored, which its Run's page
    -- names once it is decided and the drafts are gone.
    recipe_draft_names text[] NOT NULL DEFAULT '{}',
    -- The last Slot it plans, its Cycle's as it was planned: it replaces the Cycle's Plan to
    -- there. A Slot with a Deviation is left empty.
    last_on            date NOT NULL,
    last_kind          text NOT NULL CHECK (last_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, run_id) REFERENCES cycle_run (user_id, run_id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX plan_proposal_one_pending ON plan_proposal (user_id) WHERE status = 'pending';

ALTER TABLE plan_proposal ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON plan_proposal TO authenticated;
GRANT UPDATE (status, decided_at, ended_by) ON plan_proposal TO authenticated;
CREATE POLICY own_rows ON plan_proposal
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A planner's Recipe Drafts belong to the Plan Proposal that prepares them, as the Recipe
-- it drafts, written as draft_recipe took it. They stay with it when it is rejected or
-- ends; approving it accepts them into the Recipe Library.
CREATE TABLE proposal_recipe_draft (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          uuid NOT NULL DEFAULT current_user_id(),
    plan_proposal_id bigint NOT NULL,
    document         jsonb NOT NULL,
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, plan_proposal_id) REFERENCES plan_proposal (user_id, id) ON DELETE CASCADE
);

ALTER TABLE proposal_recipe_draft ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, DELETE ON proposal_recipe_draft TO authenticated;
CREATE POLICY own_rows ON proposal_recipe_draft
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A Plan Proposal's Prep Sessions, each at a Slot: of a Recipe, a Recipe Draft until its
-- Plan Proposal is approved, its Portions all of one size; or of an Ingredient set out as
-- it is, quantity of it for each Portion.
CREATE TABLE prep_session (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          uuid NOT NULL DEFAULT current_user_id(),
    plan_proposal_id bigint NOT NULL,
    prepared_on      date NOT NULL,
    prepared_kind    text NOT NULL CHECK (prepared_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    recipe_id        bigint,
    size             numeric CHECK (size BETWEEN 0.75 AND 1.5),
    ingredient_id    bigint,
    quantity         numeric(8, 1) CHECK (quantity > 0),
    draft_id         bigint,
    unit             text,
    CHECK ((recipe_id IS NULL AND draft_id IS NULL) = (size IS NULL)),
    CHECK ((ingredient_id IS NULL) = (quantity IS NULL)),
    CHECK (num_nonnulls(recipe_id, draft_id, ingredient_id) = 1),
    CONSTRAINT prep_session_unit_check CHECK ((ingredient_id IS NULL) = (unit IS NULL)),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, plan_proposal_id) REFERENCES plan_proposal (user_id, id) ON DELETE CASCADE,
    -- Named, so recipes picks the refusal of a Recipe's delete by the name.
    CONSTRAINT prep_session_recipe_fkey FOREIGN KEY (user_id, recipe_id)
        REFERENCES recipe (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    -- Deferred also so approving can delete the Recipe Drafts before pointing their Prep
    -- Sessions at the Recipes.
    FOREIGN KEY (user_id, draft_id) REFERENCES proposal_recipe_draft (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT prep_session_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE prep_session ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON prep_session TO authenticated;
GRANT UPDATE (recipe_id, draft_id) ON prep_session TO authenticated;
CREATE POLICY own_rows ON prep_session
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- The Portions a Prep Session yields, in order: where each is kept, and its Slot, if any.
-- A later Plan Proposal of the Cycle puts one in a Slot again by its id, while the Kitchen
-- Ledger doesn't hold the Portion yet.
CREATE TABLE planned_portion (
    prep_session_id bigint NOT NULL,
    position        integer NOT NULL,
    user_id         uuid NOT NULL DEFAULT current_user_id(),
    location        text NOT NULL CHECK (location IN ('pantry', 'fridge', 'freezer')),
    eat_on          date,
    eat_kind        text CHECK (eat_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    id              bigint GENERATED ALWAYS AS IDENTITY,
    CHECK ((eat_on IS NULL) = (eat_kind IS NULL)),
    PRIMARY KEY (prep_session_id, position),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, prep_session_id) REFERENCES prep_session (user_id, id) ON DELETE CASCADE
);

ALTER TABLE planned_portion ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON planned_portion TO authenticated;
CREATE POLICY own_rows ON planned_portion
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A User's Portions, each one ready-to-eat serving with its values per Portion; fibre and
-- sugar are null when unknown, which is never 0. A Portion has no Storage Location or
-- status: where it is and whether the kitchen still holds it are what its Movements add up
-- to (ADR-0013). One a Prep Session prepared records the Planned Portion it came from, so a
-- Slot that Planned Portion fills, in whichever Plan Proposal, is filled by it.
CREATE TABLE portion (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id            uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    name               text NOT NULL CHECK (name <> ''),
    kcal               numeric(5, 1) NOT NULL CHECK (kcal >= 0),
    protein            numeric(5, 1) NOT NULL CHECK (protein >= 0),
    carbs              numeric(5, 1) NOT NULL CHECK (carbs >= 0),
    fat                numeric(5, 1) NOT NULL CHECK (fat >= 0),
    fibre              numeric(5, 1) CHECK (fibre >= 0),
    sugar              numeric(5, 1) CHECK (sugar >= 0),
    planned_portion_id bigint,
    UNIQUE (user_id, id),
    UNIQUE (user_id, planned_portion_id),
    FOREIGN KEY (user_id, planned_portion_id) REFERENCES planned_portion (user_id, id) DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE portion ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON portion TO authenticated;
CREATE POLICY own_rows ON portion
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- What a Plan Proposal puts in a Slot without preparing it: a Portion the Kitchen Ledger
-- holds without one, or a Planned Portion an earlier Prep Session of its Cycle prepared.
CREATE TABLE kept_portion (
    plan_proposal_id   bigint NOT NULL,
    portion_id         bigint,
    user_id            uuid NOT NULL DEFAULT current_user_id(),
    eat_on             date NOT NULL,
    eat_kind           text NOT NULL CHECK (eat_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    planned_portion_id bigint,
    CHECK ((portion_id IS NULL) <> (planned_portion_id IS NULL)),
    UNIQUE (plan_proposal_id, portion_id),
    UNIQUE (plan_proposal_id, planned_portion_id),
    FOREIGN KEY (user_id, plan_proposal_id) REFERENCES plan_proposal (user_id, id) ON DELETE CASCADE,
    FOREIGN KEY (user_id, portion_id) REFERENCES portion (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (user_id, planned_portion_id) REFERENCES planned_portion (user_id, id) ON DELETE CASCADE
);

ALTER TABLE kept_portion ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON kept_portion TO authenticated;
CREATE POLICY own_rows ON kept_portion
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A Plan Proposal's freezer splits, in order: how much of an Ingredient goes in the freezer
-- when the Delivery is put away.
CREATE TABLE freezer_split (
    plan_proposal_id bigint NOT NULL,
    position         integer NOT NULL,
    user_id          uuid NOT NULL DEFAULT current_user_id(),
    ingredient_id    bigint NOT NULL,
    quantity         numeric(8, 1) NOT NULL CHECK (quantity > 0),
    unit             text NOT NULL,
    PRIMARY KEY (plan_proposal_id, position),
    FOREIGN KEY (user_id, plan_proposal_id) REFERENCES plan_proposal (user_id, id) ON DELETE CASCADE,
    CONSTRAINT freezer_split_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE freezer_split ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON freezer_split TO authenticated;
CREATE POLICY own_rows ON freezer_split
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- What the User tells the planner about one Cycle, newest last: given when rejecting a
-- Plan Proposal (the one it rejected) or asking for changes (none).
CREATE TABLE planning_note (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          uuid NOT NULL DEFAULT current_user_id(),
    cycle_id         bigint NOT NULL,
    note             text NOT NULL CHECK (note <> ''),
    given_at         timestamptz NOT NULL,
    plan_proposal_id bigint,
    FOREIGN KEY (user_id, cycle_id) REFERENCES cycle (user_id, id) ON DELETE CASCADE,
    FOREIGN KEY (user_id, plan_proposal_id) REFERENCES plan_proposal (user_id, id) ON DELETE CASCADE
);

CREATE INDEX ON planning_note (user_id, cycle_id);

ALTER TABLE planning_note ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON planning_note TO authenticated;
CREATE POLICY own_rows ON planning_note
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A Cycle's fixed Grocery List, a line per Ingredient: written when its Delivery is marked
-- ordered, and deleted by undoing that.
CREATE TABLE grocery_line (
    cycle_id      bigint NOT NULL,
    user_id       uuid NOT NULL DEFAULT current_user_id(),
    ingredient_id bigint NOT NULL,
    quantity      numeric(8, 1) NOT NULL CHECK (quantity > 0),
    unit          text NOT NULL,
    PRIMARY KEY (cycle_id, ingredient_id),
    FOREIGN KEY (user_id, cycle_id) REFERENCES cycle (user_id, id) ON DELETE CASCADE,
    CONSTRAINT grocery_line_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED
);

ALTER TABLE grocery_line ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT, DELETE ON grocery_line TO authenticated;
CREATE POLICY own_rows ON grocery_line
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- A User's Deviations. A Meal Out, a skip and a swap are each on the Slot of its day and
-- kind, whichever Cycle that falls in: it outlives a Delivery moved or a Cycle dropped. A
-- discard, of Portions held now, and a Prep Session not prepared are on no Slot. One
-- removed or changed is kept, marked removed: a Slot, or a Prep Session, has at most one
-- standing.
--
-- A Meal Out and a swap keep the values they were logged with, fibre and sugar null when
-- unknown; the others have none. A swap ate one Portion, picked once the kitchen is held,
-- or Stock Items as they are, never both. A discard's Portions are those its Movement
-- lists.
--
-- It was once named exception, as its sequence and some of its constraints still are.
CREATE TABLE deviation (
    id              bigint GENERATED ALWAYS AS IDENTITY (SEQUENCE NAME exception_id_seq) PRIMARY KEY,
    user_id         uuid NOT NULL DEFAULT current_user_id()
        CONSTRAINT exception_user_id_fkey REFERENCES "user" (id) ON DELETE CASCADE,
    slot_on         date,
    slot_kind       text CONSTRAINT exception_slot_kind_check CHECK (slot_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    kind            text NOT NULL CHECK (kind IN ('meal_out', 'skipped', 'swapped', 'discarded', 'not_prepared')),
    kcal            integer CONSTRAINT exception_kcal_check CHECK (kcal >= 0),
    protein         integer CONSTRAINT exception_protein_check CHECK (protein >= 0),
    carbs           integer CONSTRAINT exception_carbs_check CHECK (carbs >= 0),
    fat             integer CONSTRAINT exception_fat_check CHECK (fat >= 0),
    fibre           integer CONSTRAINT exception_fibre_check CHECK (fibre >= 0),
    sugar           integer CONSTRAINT exception_sugar_check CHECK (sugar >= 0),
    logged_at       timestamptz NOT NULL,
    removed_at      timestamptz,
    -- The Cycle whose Plan relied on the Deviation as it was logged, or on its removal as it
    -- was removed: it awaits a Plan Proposal of that Cycle until one whose Run started since
    -- is approved. Null otherwise, and once the Cycle is dropped.
    awaits_cycle_id bigint,
    -- Whether it was logged before its Slot passed, whatever it was changed to since.
    logged_ahead    boolean NOT NULL,
    swap_portion_id bigint,
    -- Whether a swap's fibre and sugar are a floor: some of the Stock Items it ate don't
    -- know theirs.
    fibre_floor     boolean NOT NULL DEFAULT false,
    sugar_floor     boolean NOT NULL DEFAULT false,
    prep_session_id bigint,
    CONSTRAINT deviation_slot_check CHECK (
        (kind IN ('discarded', 'not_prepared')) = (slot_on IS NULL) AND (slot_on IS NULL) = (slot_kind IS NULL)
        AND (kind = 'not_prepared') = (prep_session_id IS NOT NULL)
    ),
    CONSTRAINT deviation_values_check CHECK (CASE kind
        WHEN 'skipped' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'discarded' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'not_prepared' THEN num_nonnulls(kcal, protein, carbs, fat, fibre, sugar, swap_portion_id) = 0
        WHEN 'meal_out' THEN num_nulls(kcal, protein, carbs, fat) = 0 AND swap_portion_id IS NULL
        ELSE num_nulls(kcal, protein, carbs, fat) = 0
    END),
    CONSTRAINT deviation_floors_check CHECK (kind = 'swapped' OR NOT (fibre_floor OR sugar_floor)),
    UNIQUE (user_id, id),
    FOREIGN KEY (user_id, awaits_cycle_id) REFERENCES cycle (user_id, id) ON DELETE SET NULL (awaits_cycle_id),
    FOREIGN KEY (user_id, swap_portion_id) REFERENCES portion (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (user_id, prep_session_id) REFERENCES prep_session (user_id, id) DEFERRABLE INITIALLY DEFERRED
);

CREATE UNIQUE INDEX deviation_standing ON deviation (user_id, slot_on, slot_kind) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX deviation_not_prepared_standing ON deviation (user_id, prep_session_id) WHERE removed_at IS NULL;
CREATE INDEX deviation_awaits ON deviation (user_id, awaits_cycle_id) WHERE awaits_cycle_id IS NOT NULL;

ALTER TABLE deviation ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON deviation TO authenticated;
GRANT UPDATE (removed_at, awaits_cycle_id, swap_portion_id) ON deviation TO authenticated;
CREATE POLICY own_rows ON deviation
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- The Stock Items a swap ate as they are, in the order listed: each Ingredient's name and
-- unit as they were, so the swap still reads once the Ingredient is deleted.
CREATE TABLE deviation_stock_item (
    user_id       uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    deviation_id  bigint NOT NULL,
    position      integer NOT NULL,
    ingredient_id bigint,
    name          text NOT NULL CHECK (name <> ''),
    unit          text NOT NULL,
    quantity      numeric(8, 1) NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (deviation_id, position),
    FOREIGN KEY (user_id, deviation_id) REFERENCES deviation (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (user_id, ingredient_id) REFERENCES ingredient (user_id, id) ON DELETE SET NULL (ingredient_id)
);

CREATE INDEX ON deviation_stock_item (user_id, ingredient_id);

ALTER TABLE deviation_stock_item ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON deviation_stock_item TO authenticated;
CREATE POLICY own_rows ON deviation_stock_item
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- The Kitchen Ledger (ADR-0013): every change to what the kitchen holds, append-only, so
-- the User's role may insert and read Movements but never update or delete one. Stock Items
-- are not stored: they are what the Movements add up to, per Ingredient and Storage
-- Location.
--
-- A Movement is about one Ingredient, with change the signed quantity in unit, or a set of
-- Portions, which movement_portion lists, with change the whole number of them and no unit.
-- Its cause is a kind plus, in cause_ref, the Prep Session or Deviation behind it, if any.
-- assumed says whether Dandori assumed it or the User reported it, and the Slot is the one
-- it is at, whose time it may be later than.
CREATE TABLE movement (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id          uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    happened_at      timestamptz NOT NULL,
    ingredient_id    bigint,
    storage_location text NOT NULL CHECK (storage_location IN ('pantry', 'fridge', 'freezer')),
    change           numeric(8, 1) NOT NULL,
    cause_kind       text NOT NULL CHECK (
        cause_kind IN ('counted', 'moved', 'staple', 'added', 'delivered', 'used_up', 'prepared', 'eaten', 'thawed', 'not_eaten', 'undone', 'discarded', 'not_prepared')
    ),
    cause_ref        bigint,
    note             text CHECK (note <> ''),
    believed         numeric(8, 1) CHECK (believed >= 0),
    stated           numeric(8, 1) CHECK (stated >= 0),
    moved_to         text CHECK (moved_to IN ('pantry', 'fridge', 'freezer')),
    slot_on          date,
    slot_kind        text CHECK (slot_kind IN ('breakfast', 'lunch', 'snack', 'dinner')),
    assumed          boolean NOT NULL,
    unit             text,
    CONSTRAINT movement_portions_whole_check CHECK (ingredient_id IS NOT NULL OR change = trunc(change)),
    CONSTRAINT movement_unit_check CHECK ((ingredient_id IS NULL) = (unit IS NULL)),
    CONSTRAINT movement_slot_check CHECK ((slot_on IS NULL) = (slot_kind IS NULL)),
    -- A Count keeps what Dandori believed and what the User stated, whose difference is its
    -- change.
    CHECK (cause_kind <> 'counted' OR (believed IS NOT NULL AND stated IS NOT NULL AND change = stated - believed)),
    -- Marking an Ingredient a Staple counts each of its Stock Items to nothing: a Count of
    -- its own cause, which keeps what Dandori believed, states nothing and has no note.
    CONSTRAINT movement_staple_check CHECK (
        cause_kind <> 'staple'
        OR (believed > 0 AND stated = 0 AND change = -believed AND note IS NULL)
    ),
    CONSTRAINT movement_added_check CHECK (
        cause_kind <> 'added'
        OR (ingredient_id IS NULL AND change > 0 AND believed IS NULL AND stated IS NULL)
    ),
    -- What a Delivery put away adds to a Stock Item.
    CONSTRAINT movement_delivered_check CHECK (
        cause_kind <> 'delivered'
        OR (ingredient_id IS NOT NULL AND moved_to IS NULL AND change > 0 AND believed IS NULL AND stated IS NULL)
    ),
    -- A move is one Movement from storage_location to moved_to, so the Kitchen Ledger shows
    -- it as a single event on both Stock Items: change, above nothing, is how much goes. It
    -- keeps no believed or stated: what each Stock Item held before and after is what the
    -- Movements add up to.
    CONSTRAINT movement_moved_check CHECK (
        CASE
            WHEN cause_kind IN ('moved', 'thawed') THEN moved_to IS NOT NULL AND moved_to <> storage_location AND change > 0
                AND believed IS NULL AND stated IS NULL
            ELSE moved_to IS NULL
        END
    ),
    -- Assumed, as the Plan happens at its Slots' times: a Prep Session, in cause_ref, uses up
    -- Stock Items and prepares its Portions; the Portion filling a Slot is eaten; and frozen
    -- food is thawed the evening before, a Stock Item for the Prep Session in cause_ref or a
    -- Portion for the Slot it fills.
    --
    -- Reported, each with its Deviation in cause_ref: a swap eats a Portion or some of a
    -- Stock Item; a Portion assumed eaten is held again (not_eaten); a discard's Portions are
    -- gone, on no Slot; a Prep Session not prepared gives back what it used up and takes away
    -- its Portions; and removing the Deviation undoes any of them. One changes nothing where
    -- a Count since stands.
    CONSTRAINT movement_assumed_check CHECK (
        assumed = (cause_kind IN ('delivered', 'used_up', 'prepared', 'thawed') OR cause_kind = 'eaten' AND cause_ref IS NULL)
        AND CASE cause_kind
            WHEN 'used_up' THEN ingredient_id IS NOT NULL AND change < 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'prepared' THEN ingredient_id IS NULL AND change > 0 AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'eaten' THEN slot_on IS NOT NULL AND CASE
                WHEN cause_ref IS NULL THEN ingredient_id IS NULL AND change = -1
                ELSE ingredient_id IS NOT NULL AND change < 0 OR ingredient_id IS NULL AND change = -1
            END
            WHEN 'thawed' THEN storage_location = 'freezer' AND moved_to = 'fridge' AND slot_on IS NOT NULL
                AND (ingredient_id IS NULL) = (cause_ref IS NULL)
            WHEN 'not_eaten' THEN ingredient_id IS NULL AND change IN (0, 1) AND cause_ref IS NOT NULL AND slot_on IS NOT NULL
            WHEN 'discarded' THEN ingredient_id IS NULL AND change < 0 AND cause_ref IS NOT NULL AND slot_on IS NULL
            WHEN 'not_prepared' THEN cause_ref IS NOT NULL AND slot_on IS NOT NULL
                AND (ingredient_id IS NOT NULL AND change > 0 OR ingredient_id IS NULL AND change IN (-1, 0))
            WHEN 'undone' THEN cause_ref IS NOT NULL AND CASE
                WHEN slot_on IS NULL THEN ingredient_id IS NULL AND change >= 0
                ELSE ingredient_id IS NOT NULL AND change <> 0 OR ingredient_id IS NULL AND change IN (-1, 0, 1)
            END
            ELSE slot_on IS NULL AND cause_ref IS NULL
        END
    ),
    UNIQUE (user_id, id),
    -- The last key into ingredient made, so at a commit its check runs after the others
    -- (Postgres runs a row's deferred checks in their triggers' order, which is the order
    -- they were made): a Recipe or a Plan using the Ingredient is the refusal the User sees
    -- before its Movements.
    CONSTRAINT movement_ingredient_fkey FOREIGN KEY (user_id, ingredient_id, unit)
        REFERENCES ingredient (user_id, id, unit) DEFERRABLE INITIALLY DEFERRED
);

CREATE INDEX ON movement (user_id, happened_at, id);
-- A Count, a move and a Stock Item page read one Ingredient's Movements.
CREATE INDEX ON movement (user_id, ingredient_id, happened_at, id);

ALTER TABLE movement ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON movement TO authenticated;
CREATE POLICY own_rows ON movement
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- The Portions a Movement is about: one act is one Movement. Append-only as Movements are.
CREATE TABLE movement_portion (
    user_id     uuid NOT NULL DEFAULT current_user_id() REFERENCES "user" (id) ON DELETE CASCADE,
    movement_id bigint NOT NULL,
    portion_id  bigint NOT NULL,
    PRIMARY KEY (movement_id, portion_id),
    FOREIGN KEY (user_id, movement_id) REFERENCES movement (user_id, id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (user_id, portion_id) REFERENCES portion (user_id, id) DEFERRABLE INITIALLY DEFERRED
);

CREATE INDEX ON movement_portion (user_id, portion_id);

ALTER TABLE movement_portion ENABLE ROW LEVEL SECURITY;
GRANT SELECT, INSERT ON movement_portion TO authenticated;
CREATE POLICY own_rows ON movement_portion
    USING (user_id = (SELECT current_user_id()))
    WITH CHECK (user_id = (SELECT current_user_id()));

-- +goose Down
DROP TABLE movement_portion, movement, deviation_stock_item, deviation, grocery_line, planning_note,
    freezer_split, kept_portion, portion, planned_portion, prep_session, proposal_recipe_draft,
    plan_proposal, cycle_run, cycle, recipe_draft_outcome, recipe_draft, trace_event, run,
    recipe_ingredient, recipe, ingredient, today_visit, kitchen, profile, "user";
DROP FUNCTION current_user_id();
DROP EXTENSION IF EXISTS vector;
