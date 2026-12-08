package planning

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
	"github.com/simopzz/dandori/internal/ingredients"
	"github.com/simopzz/dandori/internal/recipes"
	"github.com/simopzz/dandori/internal/runs"
)

// lockPlanning takes the signed-in User's planning lock until the transaction ends, so
// opening, dropping and planning their Cycles each wait their turn. It is an advisory
// lock, needing no row; a hash collision with another User only makes the two wait on
// each other.
func lockPlanning(ctx context.Context, q db.Querier) error {
	_, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('planning'), hashtext(current_user_id()::text))`)
	return err
}

// loadOpenCycles reads the signed-in User's `current` and `upcoming` Cycles at `now`,
// each nil when they have none, as loadCycles has them.
func loadOpenCycles(ctx context.Context, q db.Querier, now time.Time) (current, upcoming *domain.Cycle, err error) {
	cycles, err := loadCycles(ctx, q, now.Location())
	if err != nil {
		return nil, nil, err
	}
	for i, status := range domain.CycleStatuses(cycles, now) {
		switch status {
		case domain.Current:
			current = &cycles[i]
		case domain.Upcoming:
			upcoming = &cycles[i]
		}
	}
	return current, upcoming, nil
}

// loadCycles reads every Cycle of the signed-in User's, in the order of their Deliveries,
// its dates as days in `zone`, each lasting Until the next one's Delivery arrives and its
// Delivery Arrived once put away. It has no WHERE on purpose: run in db.AsUser, row-level
// security leaves only their rows.
func loadCycles(ctx context.Context, q db.Querier, zone *time.Location) ([]domain.Cycle, error) {
	rows, err := q.Query(ctx, `
		SELECT id, delivery_on, extract(epoch FROM window_from)::int / 60, extract(epoch FROM window_to)::int / 60, ends_on, ordered_at,
			put_away_at IS NOT NULL, needs_proposal_since,
			(SELECT count(*) FROM deviation d WHERE d.awaits_cycle_id = cycle.id)
		FROM cycle ORDER BY delivery_on, window_to`)
	if err != nil {
		return nil, err
	}
	cycles, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Cycle, error) {
		var c domain.Cycle
		var ordered, needsProposalSince *time.Time
		var away bool
		err := row.Scan(&c.ID, &c.Delivery.On, &c.Delivery.From, &c.Delivery.To, &c.Ends, &ordered, &away, &needsProposalSince, &c.AwaitingChanges)
		c.Delivery.On, c.Ends, c.Delivery.State = inZone(c.Delivery.On, zone), inZone(c.Ends, zone), domain.Tentative
		if ordered != nil {
			c.Delivery.OrderedAt, c.Delivery.State = *ordered, domain.Ordered
		}
		if away {
			c.Delivery.State = domain.Arrived
		}
		if needsProposalSince != nil {
			c.NeedsProposalSince = *needsProposalSince
		}
		return c, err
	})
	for i := 1; i < len(cycles); i++ {
		cycles[i-1].Until = cycles[i].Delivery.Arrives()
	}
	return cycles, err
}

// saveCycle adds `c` to the signed-in User's Cycles, and is its `id`.
func saveCycle(ctx context.Context, q db.Querier, c domain.Cycle) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO cycle (delivery_on, window_from, window_to, ends_on) VALUES ($1, $2, $3, $4) RETURNING id`,
		c.Delivery.On.Format(time.DateOnly), c.Delivery.From.String(), c.Delivery.To.String(), c.Ends.Format(time.DateOnly)).Scan(&id)
	return id, err
}

// deleteCycle deletes the signed-in User's Cycle `id`.
func deleteCycle(ctx context.Context, q db.Querier, id int64) error {
	_, err := q.Exec(ctx, `DELETE FROM cycle WHERE id = $1`, id)
	return err
}

// markNeedsProposal records that the Plan of the signed-in User's Cycle `cycleID` needs a
// new Plan Proposal since `at`.
func markNeedsProposal(ctx context.Context, q db.Querier, cycleID int64, at time.Time) error {
	_, err := q.Exec(ctx, `UPDATE cycle SET needs_proposal_since = $2 WHERE id = $1`, cycleID, at)
	return err
}

// clearNeedsProposal records that the Plan of the Cycle the signed-in User's Plan
// Proposal `proposalID` plans needs no new one, unless it has since after that one's Run
// started. At the same time is before it: start refuses a Run told the kitchen before.
func clearNeedsProposal(ctx context.Context, q db.Querier, proposalID int64) error {
	_, err := q.Exec(ctx, `
		UPDATE cycle c SET needs_proposal_since = NULL
		FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id JOIN run r ON r.id = cr.run_id
		WHERE pp.id = $1 AND c.id = cr.cycle_id AND c.needs_proposal_since <= r.started_at`, proposalID)
	return err
}

// markOrdered marks the Delivery of the signed-in User's Cycle `cycleID` ordered at `at`,
// fixing its Grocery List as `lines`, unless it is marked already.
func markOrdered(ctx context.Context, q db.Querier, cycleID int64, at time.Time, lines []domain.GroceryLine) error {
	tag, err := q.Exec(ctx, `UPDATE cycle SET ordered_at = $2 WHERE id = $1 AND ordered_at IS NULL`, cycleID, at)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return saveGroceryLines(ctx, q, cycleID, lines)
}

// putAway records the Delivery of the signed-in User's Cycle `cycleID` put away at `at`,
// fixing its Grocery List as `lines` unless it was marked ordered, and is false, writing
// nothing, if it was put away already.
func putAway(ctx context.Context, q db.Querier, cycleID int64, at time.Time, lines []domain.GroceryLine) (bool, error) {
	var ordered bool
	err := q.QueryRow(ctx, `UPDATE cycle SET put_away_at = $2 WHERE id = $1 AND put_away_at IS NULL RETURNING ordered_at IS NOT NULL`, cycleID, at).Scan(&ordered)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	case ordered:
		return true, nil
	}
	return true, saveGroceryLines(ctx, q, cycleID, lines)
}

// saveGroceryLines fixes the Grocery List of the signed-in User's Cycle `cycleID`
// as `lines`.
func saveGroceryLines(ctx context.Context, q db.Querier, cycleID int64, lines []domain.GroceryLine) error {
	for _, l := range lines {
		_, err := q.Exec(ctx, `INSERT INTO grocery_line (cycle_id, ingredient_id, quantity) VALUES ($1, $2, $3)`,
			cycleID, l.Ingredient.ID, l.Quantity.Number())
		if err != nil {
			return err
		}
	}
	return nil
}

// undoOrdered makes the Delivery of the signed-in User's Cycle `cycleID` tentative again,
// deleting its fixed Grocery List.
func undoOrdered(ctx context.Context, q db.Querier, cycleID int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM grocery_line WHERE cycle_id = $1`, cycleID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE cycle SET ordered_at = NULL WHERE id = $1`, cycleID)
	return err
}

// loadGroceryLines is the fixed Grocery List of the signed-in User's Cycle `cycleID`: how
// much it buys of each Ingredient, by its id.
func loadGroceryLines(ctx context.Context, q db.Querier, cycleID int64) (map[int64]domain.Quantity, error) {
	var ingredientID int64
	var quantity float64
	lines := map[int64]domain.Quantity{}
	rows, _ := q.Query(ctx, `SELECT ingredient_id, quantity::float8 FROM grocery_line WHERE cycle_id = $1`, cycleID)
	_, err := pgx.ForEachRow(rows, []any{&ingredientID, &quantity}, func() error {
		lines[ingredientID] = domain.QuantityOf(quantity)
		return nil
	})
	return lines, err
}

// planningBusy reports whether the signed-in User has a planning Run going other than the
// Run `except`, or a pending Plan Proposal, for any Cycle.
func planningBusy(ctx context.Context, q db.Querier, except int64) (busy bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM run WHERE kind = $1 AND status = $2 AND id <> $3)
			OR EXISTS (SELECT 1 FROM plan_proposal WHERE status = $4)`,
		planningKind, runs.Going, except, domain.Pending).Scan(&busy)
	return busy, err
}

// busyCycles are the ids of the signed-in User's Cycles with a pending Plan Proposal or a
// planning Run going.
func busyCycles(ctx context.Context, q db.Querier) ([]int64, error) {
	rows, _ := q.Query(ctx, `
		SELECT DISTINCT cr.cycle_id FROM cycle_run cr JOIN run r ON r.id = cr.run_id
		LEFT JOIN plan_proposal pp ON pp.run_id = cr.run_id
		WHERE r.status = $1 OR pp.status = $2`, runs.Going, domain.Pending)
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// endPendingProposal sets to `status`, Rejected or Replaced, at `at` the signed-in User's
// pending Plan Proposal of the Cycle `cycleID`, as ended by `why`, and is whether it
// had one.
func endPendingProposal(ctx context.Context, q db.Querier, cycleID int64, status domain.PlanProposalStatus, why endCause, at time.Time) (ended bool, err error) {
	tag, err := q.Exec(ctx, `
		UPDATE plan_proposal pp SET status = $2, decided_at = $3, ended_by = $4
		FROM cycle_run cr WHERE cr.run_id = pp.run_id AND cr.cycle_id = $1 AND pp.status = $5`,
		cycleID, status, at, why, domain.Pending)
	return tag.RowsAffected() > 0, err
}

// saveCycleRun records that the Run `runID` plans the Cycle `cycleID` from the
// Slot `first`.
func saveCycleRun(ctx context.Context, q db.Querier, runID, cycleID int64, first domain.Slot) error {
	_, err := q.Exec(ctx, `INSERT INTO cycle_run (run_id, cycle_id, first_on, first_kind) VALUES ($1, $2, $3, $4)`,
		runID, cycleID, first.On.Format(time.DateOnly), first.Kind)
	return err
}

// goingRunID is the id of the signed-in User's planning Run going for the Cycle
// `cycleID`, or 0.
func goingRunID(ctx context.Context, q db.Querier, cycleID int64) (runID int64, err error) {
	err = q.QueryRow(ctx, `
		SELECT coalesce(max(r.id), 0) FROM cycle_run cr JOIN run r ON r.id = cr.run_id
		WHERE cr.cycle_id = $1 AND r.status = $2`, cycleID, runs.Going).Scan(&runID)
	return runID, err
}

// saveProposal stores `plan`, summed up by `summary`, as the pending Plan Proposal of the
// planning Run `runID`, planning to the Slot `last`, with the Targets it aimed at, its
// Plan Verdict `v`'s days and misses, and those of the Recipe Drafts `recipeDrafts` that
// it prepares, as the Run is stored succeeded: a Run cancelled meanwhile, by the User,
// its Cycle dropped or a Delivery taken as arrived, never stores it, and the unique index
// keeps a second one from pending. One stored after its Cycle closed, before its Delivery
// was taken as arrived, is rejected once it is.
func saveProposal(ctx context.Context, q db.Querier, runID int64, last domain.Slot, plan domain.Plan, targets domain.Targets, v domain.PlanVerdict, summary string, recipeDrafts []*recipes.ProposalRecipeDraft) error {
	var proposalID int64
	misses := v.Misses
	if misses == nil {
		misses = []domain.Miss{} // stored as [], not null
	}
	// The names of the Recipe Drafts it prepares, in the order they are stored below.
	names, named := []string{}, map[*domain.Recipe]bool{}
	for _, ps := range plan.PrepSessions {
		if ps.Recipe != nil && ps.Recipe.IsDraft() && !named[ps.Recipe] {
			names, named[ps.Recipe] = append(names, ps.Recipe.Name), true
		}
	}
	err := q.QueryRow(ctx, `
		INSERT INTO plan_proposal (run_id, status, summary, targets, misses, days_before, days, recipe_draft_names, last_on, last_kind)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
		runID, domain.Pending, summary, targets, misses, v.TrailingDays, v.Days, names, last.On.Format(time.DateOnly), last.Kind).Scan(&proposalID)
	if err != nil {
		return err
	}
	day := func(s *domain.Slot) (*string, *domain.SlotKind) {
		if s == nil {
			return nil, nil
		}
		on := s.On.Format(time.DateOnly)
		return &on, &s.Kind
	}
	saved := map[*domain.Recipe]int64{} // the Recipe Drafts stored, by the Recipe each drafts
	for _, ps := range plan.PrepSessions {
		var recipe, draft, ingredient *int64
		var size, quantity *float64
		switch {
		case ps.Recipe != nil && ps.Recipe.IsDraft():
			if _, ok := saved[ps.Recipe]; !ok {
				i := slices.IndexFunc(recipeDrafts, func(d *recipes.ProposalRecipeDraft) bool { return &d.Recipe == ps.Recipe })
				if i < 0 {
					return errors.New("a Prep Session prepares a Recipe neither in the Recipe Library nor drafted")
				}
				if saved[ps.Recipe], err = saveRecipeDraft(ctx, q, proposalID, recipeDrafts[i].Document()); err != nil {
					return err
				}
			}
			d := saved[ps.Recipe]
			draft, size = &d, &ps.Size
		case ps.Recipe != nil:
			recipe, size = &ps.Recipe.ID, &ps.Size
		default:
			q := ps.Quantity.Number()
			ingredient, quantity = &ps.Ingredient.ID, &q
		}
		on, kind := day(&ps.Slot)
		var sessionID int64
		err := q.QueryRow(ctx, `
			INSERT INTO prep_session (plan_proposal_id, prepared_on, prepared_kind, recipe_id, draft_id, size, ingredient_id, quantity)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			proposalID, on, kind, recipe, draft, size, ingredient, quantity).Scan(&sessionID)
		if err != nil {
			return err
		}
		for i, pp := range ps.Portions {
			on, kind := day(pp.Slot)
			_, err := q.Exec(ctx, `
				INSERT INTO planned_portion (prep_session_id, position, location, eat_on, eat_kind) VALUES ($1, $2, $3, $4, $5)`,
				sessionID, i, pp.Location, on, kind)
			if err != nil {
				return err
			}
		}
	}
	for _, k := range plan.UnslottedPortions {
		var portion, planned *int64
		if k.PortionID < 0 {
			planned = new(domain.PlannedID(k.PortionID)) // PlannedID negates both ways
		} else {
			portion = &k.PortionID
		}
		_, err := q.Exec(ctx, `INSERT INTO kept_portion (plan_proposal_id, portion_id, planned_portion_id, eat_on, eat_kind) VALUES ($1, $2, $3, $4, $5)`,
			proposalID, portion, planned, k.Slot.On.Format(time.DateOnly), k.Slot.Kind)
		if err != nil {
			return err
		}
	}
	for i, fs := range plan.FreezerSplits {
		_, err := q.Exec(ctx, `INSERT INTO freezer_split (plan_proposal_id, position, ingredient_id, quantity) VALUES ($1, $2, $3, $4)`,
			proposalID, i, fs.Ingredient.ID, fs.Quantity.Number())
		if err != nil {
			return err
		}
	}
	return nil
}

// resolver is what the signed-in User's stored Plan Proposals are resolved against, their
// Recipe Library and their Ingredients, in name order: planning gets a domain.Plan only
// through it, so each Prep Session has its Recipe and Ingredient.
type resolver struct {
	library     []domain.Recipe
	ingredients []domain.Ingredient
}

// loadResolver is the signed-in User's resolver, read in `q`.
func loadResolver(ctx context.Context, q db.Querier) (r resolver, err error) {
	if r.library, err = recipes.LoadLibrary(ctx, q); err != nil {
		return r, err
	}
	r.ingredients, err = ingredients.LoadIngredients(ctx, q)
	return r, err
}

// storedSession is a Prep Session as stored, its Recipe, Recipe Draft and Ingredient by
// id only.
type storedSession struct {
	domain.PrepSession
	recipeID, draftID, ingredientID int64
}

// proposalColumns are what scanProposal reads of a plan_proposal pp and its cycle_run cr.
const proposalColumns = `pp.id, pp.status, pp.summary, cr.first_on, cr.first_kind, pp.last_on, pp.last_kind, pp.targets, pp.misses, pp.days_before, pp.days, pp.decided_at`

// scanProposal reads proposalColumns of `row`, its days in `zone`, without its Plan.
func scanProposal(row pgx.Row, zone *time.Location) (p domain.PlanProposal, err error) {
	var decided *time.Time
	err = row.Scan(&p.ID, &p.Status, &p.Summary, &p.FirstSlot.On, &p.FirstSlot.Kind, &p.LastSlot.On, &p.LastSlot.Kind, &p.Targets, &p.Verdict.Misses, &p.Verdict.TrailingDays, &p.Verdict.Days, &decided)
	if err != nil {
		return p, err
	}
	if decided != nil {
		p.DecidedAt = *decided
	}
	p.FirstSlot.On, p.LastSlot.On = inZone(p.FirstSlot.On, zone), inZone(p.LastSlot.On, zone)
	for _, d := range [][]domain.PlanDay{p.Verdict.TrailingDays, p.Verdict.Days} {
		for i := range d {
			d[i].On = inZone(d[i].On, zone)
		}
	}
	return p, nil
}

// loadPendingProposal reads the signed-in User's pending Plan Proposal of the Cycle
// `cycleID`, its days in `zone`, resolved by `r` with its Recipe Drafts, read for them
// speaking `l`, or nil when it has none.
func loadPendingProposal(ctx context.Context, q db.Querier, cycleID int64, r resolver, l domain.Language, zone *time.Location) (*domain.PlanProposal, []recipes.ProposalRecipeDraft, error) {
	p, err := scanProposal(q.QueryRow(ctx, `
		SELECT `+proposalColumns+` FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id
		WHERE cr.cycle_id = $1 AND pp.status = $2`, cycleID, domain.Pending), zone)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	stored, err := loadRecipeDrafts(ctx, q, p.ID)
	if err != nil {
		return nil, nil, err
	}
	recipeDrafts, err := readRecipeDrafts(l, r.ingredients, stored)
	if err != nil {
		return nil, nil, err
	}
	p.Plan, err = loadPlan(ctx, q, p.ID, r, zone, recipeDrafts...)
	return &p, recipeDrafts, err
}

// loadApprovedProposals reads the signed-in User's approved Plan Proposals, of any Cycle,
// that plan a Slot on or after the day `from`, filled or not, oldest first, their days in
// `zone`, resolved by `r`.
func loadApprovedProposals(ctx context.Context, q db.Querier, from time.Time, r resolver, zone *time.Location) ([]domain.PlanProposal, error) {
	rows, err := q.Query(ctx, `
		SELECT pp.id FROM plan_proposal pp WHERE pp.status = $1 AND pp.last_on >= $2 ORDER BY pp.id`, domain.Approved, from.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	return loadProposals(ctx, q, rows, r, zone)
}

// loadApprovedProposalsOf reads the signed-in User's approved Plan Proposals of the Cycle
// `cycleID`, oldest first, their days in `zone`, resolved by `r`: what they leave in
// place is its Plan (domain.Cycle.Plan).
func loadApprovedProposalsOf(ctx context.Context, q db.Querier, cycleID int64, r resolver, zone *time.Location) ([]domain.PlanProposal, error) {
	rows, err := q.Query(ctx, `
		SELECT pp.id FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id
		WHERE cr.cycle_id = $1 AND pp.status = $2 ORDER BY pp.id`, cycleID, domain.Approved)
	if err != nil {
		return nil, err
	}
	return loadProposals(ctx, q, rows, r, zone)
}

// loadProposals reads the Plan Proposals whose ids `rows` are, in their order, their days
// in `zone`, resolved by `r`: approved ones, whose Recipe Drafts are accepted.
func loadProposals(ctx context.Context, q db.Querier, rows pgx.Rows, r resolver, zone *time.Location) ([]domain.PlanProposal, error) {
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	var approved []domain.PlanProposal
	for _, proposalID := range ids {
		p, err := scanProposal(q.QueryRow(ctx, `
			SELECT `+proposalColumns+` FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id WHERE pp.id = $1`, proposalID), zone)
		if err != nil {
			return nil, err
		}
		if p.Plan, err = loadPlan(ctx, q, proposalID, r, zone); err != nil {
			return nil, err
		}
		approved = append(approved, p)
	}
	return approved, nil
}

// loadPlan reads the Plan of the Plan Proposal `proposalID`, its Prep Sessions, the
// Portions without a Slot it puts in Slots and its freezer splits, their days in `zone`,
// its Recipes and Ingredients found by id among `r`'s and its Recipe Drafts
// among `recipeDrafts`.
func loadPlan(ctx context.Context, q db.Querier, proposalID int64, r resolver, zone *time.Location, recipeDrafts ...recipes.ProposalRecipeDraft) (plan domain.Plan, err error) {
	in := func(t time.Time) time.Time { return inZone(t, zone) }
	rows, err := q.Query(ctx, `
		SELECT s.id, s.prepared_on, s.prepared_kind, coalesce(s.recipe_id, 0), coalesce(s.draft_id, 0), coalesce(s.size, 0)::float8,
			coalesce(s.ingredient_id, 0), coalesce(s.quantity, 0)::float8, p.id, p.location, p.eat_on, coalesce(p.eat_kind, '')
		FROM prep_session s JOIN planned_portion p ON p.prep_session_id = s.id
		WHERE s.plan_proposal_id = $1 ORDER BY s.id, p.position`, proposalID)
	if err != nil {
		return plan, err
	}
	var sessions []storedSession
	var last int64
	for rows.Next() {
		var sessionID int64
		var ps storedSession
		var quantity float64
		var pp domain.PlannedPortion
		var eatOn *time.Time
		var eatKind domain.SlotKind
		err := rows.Scan(&sessionID, &ps.Slot.On, &ps.Slot.Kind, &ps.recipeID, &ps.draftID, &ps.Size, &ps.ingredientID, &quantity, &pp.ID, &pp.Location, &eatOn, &eatKind)
		if err != nil {
			rows.Close()
			return plan, err
		}
		if eatOn != nil {
			pp.Slot = &domain.Slot{On: in(*eatOn), Kind: eatKind}
		}
		if sessionID != last {
			ps.ID, ps.Slot.On, ps.Quantity = sessionID, in(ps.Slot.On), domain.QuantityOf(quantity)
			sessions = append(sessions, ps)
			last = sessionID
		}
		session := &sessions[len(sessions)-1]
		session.Portions = append(session.Portions, pp)
	}
	if err := rows.Err(); err != nil {
		return plan, err
	}
	rows, _ = q.Query(ctx, `
		SELECT coalesce(portion_id, -planned_portion_id), eat_on, eat_kind FROM kept_portion
		WHERE plan_proposal_id = $1 ORDER BY eat_on`, proposalID) // -: domain.PlannedID
	plan.UnslottedPortions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (k domain.UnslottedPortion, err error) {
		err = row.Scan(&k.PortionID, &k.Slot.On, &k.Slot.Kind)
		k.Slot.On = in(k.Slot.On)
		return k, err
	})
	if err != nil {
		return plan, err
	}
	rows, _ = q.Query(ctx, `SELECT ingredient_id, quantity::float8 FROM freezer_split WHERE plan_proposal_id = $1 ORDER BY position`, proposalID)
	splits, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (fs domain.FreezerSplit, err error) {
		var quantity float64
		err = row.Scan(&fs.Ingredient.ID, &quantity)
		fs.Quantity = domain.QuantityOf(quantity)
		return fs, err
	})
	if err != nil {
		return plan, err
	}
	library := map[int64]*domain.Recipe{}
	for i := range r.library {
		library[r.library[i].ID] = &r.library[i]
	}
	byDraftID := map[int64]*domain.Recipe{}
	for i := range recipeDrafts {
		byDraftID[recipeDrafts[i].ID] = &recipeDrafts[i].Recipe
	}
	ingredientByID := map[int64]*domain.Ingredient{}
	for i := range r.ingredients {
		ingredientByID[r.ingredients[i].ID] = &r.ingredients[i]
	}
	for _, ps := range sessions {
		ps.Recipe, ps.Ingredient = cmp.Or(library[ps.recipeID], byDraftID[ps.draftID]), ingredientByID[ps.ingredientID]
		plan.PrepSessions = append(plan.PrepSessions, ps.PrepSession)
	}
	for _, fs := range splits {
		if ing := ingredientByID[fs.Ingredient.ID]; ing != nil {
			plan.FreezerSplits = append(plan.FreezerSplits, domain.FreezerSplit{Ingredient: *ing, Quantity: fs.Quantity})
		}
	}
	return plan, nil
}

// loadPlanningStatus reads what the planning status of the signed-in User's Cycle
// `cycleID` comes from, in its planning Runs and their Plan Proposals: whether one is
// `pending`, one `going`, one approved so it is `planned`, and whether the
// latest `failed`.
func loadPlanningStatus(ctx context.Context, q db.Querier, cycleID int64) (pending, going, planned, failed bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT coalesce(bool_or(pp.status = $2), false), coalesce(bool_or(r.status = $3), false),
			coalesce(bool_or(pp.status = $4), false), coalesce((array_agg(r.status ORDER BY r.id DESC))[1] = $5, false)
		FROM cycle_run cr JOIN run r ON r.id = cr.run_id LEFT JOIN plan_proposal pp ON pp.run_id = r.id
		WHERE cr.cycle_id = $1`, cycleID, domain.Pending, runs.Going, domain.Approved, runs.Failed).Scan(&pending, &going, &planned, &failed)
	return pending, going, planned, failed, err
}

// hasPlan reports whether the signed-in User's Cycle `cycleID` has a Plan: a Plan
// Proposal of it they approved.
func hasPlan(ctx context.Context, q db.Querier, cycleID int64) (planned bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id
			WHERE cr.cycle_id = $1 AND pp.status = $2)`, cycleID, domain.Approved).Scan(&planned)
	return planned, err
}

// cycleOfPending is the Cycle and the `first` and `last` Slots planned, their days in
// `zone`, of the signed-in User's Plan Proposal `proposalID` while it is pending, and
// ErrNoProposal otherwise.
func cycleOfPending(ctx context.Context, q db.Querier, proposalID int64, zone *time.Location) (cycleID int64, first, last domain.Slot, err error) {
	err = q.QueryRow(ctx, `
		SELECT cr.cycle_id, cr.first_on, cr.first_kind, pp.last_on, pp.last_kind FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id
		WHERE pp.id = $1 AND pp.status = $2`, proposalID, domain.Pending).Scan(&cycleID, &first.On, &first.Kind, &last.On, &last.Kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, first, last, ErrNoProposal
	}
	first.On, last.On = inZone(first.On, zone), inZone(last.On, zone)
	return cycleID, first, last, err
}

// PlanProposalPrepares reports whether a Plan Proposal of the signed-in User's, whatever
// its status, prepares the Recipe `recipeID`, which its Prep Sessions keep. The recipes
// feature, which this one depends on, reads it, and app wires it.
func PlanProposalPrepares(ctx context.Context, q db.Querier, recipeID int64) (prepared bool, err error) {
	err = q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM prep_session WHERE recipe_id = $1)`, recipeID).Scan(&prepared)
	return prepared, err
}

// HasCycle reports whether the signed-in User has a Cycle. The profile feature, which
// this one depends on, reads it, and app wires it.
func HasCycle(ctx context.Context, q db.Querier) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cycle)`).Scan(&exists)
	return exists, err
}

// CycleUses reports whether a Plan Proposal of the signed-in User's, whatever its status,
// uses the Ingredient `ingredientID`, which its Prep Sessions and freezer splits keep, or
// a fixed Grocery List buys it. The ingredients feature, which this one depends on, reads
// it, and app wires it.
func CycleUses(ctx context.Context, q db.Querier, ingredientID int64) (used bool, err error) {
	err = q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM prep_session WHERE ingredient_id = $1)
		OR EXISTS (SELECT 1 FROM freezer_split WHERE ingredient_id = $1)
		OR EXISTS (SELECT 1 FROM grocery_line WHERE ingredient_id = $1)`, ingredientID).Scan(&used)
	return used, err
}

// prepareAccepted has the Prep Sessions of the Recipe Draft `draftID` prepare the Recipe
// `recipeID` it was accepted as.
func prepareAccepted(ctx context.Context, q db.Querier, draftID, recipeID int64) error {
	_, err := q.Exec(ctx, `UPDATE prep_session SET recipe_id = $2, draft_id = NULL WHERE draft_id = $1`, draftID, recipeID)
	return err
}

// pendingProposalID is the `proposalID` of the signed-in User's pending Plan Proposal,
// or ErrNoProposal.
func pendingProposalID(ctx context.Context, q db.Querier) (proposalID int64, err error) {
	err = q.QueryRow(ctx, `SELECT id FROM plan_proposal WHERE status = $1`, domain.Pending).Scan(&proposalID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoProposal
	}
	return proposalID, err
}

// storedRecipeDraft is a planner's Recipe Draft as stored with its Plan Proposal: its id,
// and the Recipe it drafts as draft_recipe took it.
type storedRecipeDraft struct {
	id  int64
	doc []byte
}

// saveRecipeDraft stores `doc` as a Recipe Draft of the Plan Proposal `proposalID`, and
// is its `id`.
func saveRecipeDraft(ctx context.Context, q db.Querier, proposalID int64, doc []byte) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO proposal_recipe_draft (plan_proposal_id, document) VALUES ($1, $2) RETURNING id`,
		proposalID, doc).Scan(&id)
	return id, err
}

// loadRecipeDrafts are the Recipe Drafts of the signed-in User's Plan Proposal
// `proposalID`, in the order drafted.
func loadRecipeDrafts(ctx context.Context, q db.Querier, proposalID int64) ([]storedRecipeDraft, error) {
	rows, _ := q.Query(ctx, `SELECT id, document FROM proposal_recipe_draft WHERE plan_proposal_id = $1 ORDER BY id`, proposalID)
	return pgx.CollectRows(rows, scanRecipeDraft)
}

// deleteRecipeDrafts deletes the Recipe Drafts of the Plan Proposal `proposalID`, and is
// them, in the order drafted.
func deleteRecipeDrafts(ctx context.Context, q db.Querier, proposalID int64) ([]storedRecipeDraft, error) {
	rows, _ := q.Query(ctx, `
		WITH deleted AS (DELETE FROM proposal_recipe_draft WHERE plan_proposal_id = $1 RETURNING id, document)
		SELECT id, document FROM deleted ORDER BY id`, proposalID)
	return pgx.CollectRows(rows, scanRecipeDraft)
}

// readRecipeDrafts are the Recipe Drafts `stored`, read for a User speaking `l` against
// their Ingredients, `ingredients`.
func readRecipeDrafts(l domain.Language, ingredients []domain.Ingredient, stored []storedRecipeDraft) ([]recipes.ProposalRecipeDraft, error) {
	recipeDrafts := make([]recipes.ProposalRecipeDraft, len(stored))
	for i, d := range stored {
		var err error
		if recipeDrafts[i], err = recipes.ReadStoredProposalRecipeDraft(l, ingredients, d.id, d.doc); err != nil {
			return nil, err
		}
	}
	return recipeDrafts, nil
}

// scanRecipeDraft reads a Recipe Draft's id and document.
func scanRecipeDraft(row pgx.CollectableRow) (d storedRecipeDraft, err error) {
	return d, row.Scan(&d.id, &d.doc)
}

// inZone is the day `d` in `zone`, at midnight.
func inZone(d time.Time, zone *time.Location) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, zone)
}

// saveNote records the Planning Note `note` on the signed-in User's Cycle `cycleID`,
// given at `at`, rejecting the Plan Proposal `proposalID`, if any.
func saveNote(ctx context.Context, q db.Querier, cycleID int64, note string, at time.Time, proposalID *int64) error {
	_, err := q.Exec(ctx, `INSERT INTO planning_note (cycle_id, note, given_at, plan_proposal_id) VALUES ($1, $2, $3, $4)`,
		cycleID, note, at, proposalID)
	return err
}

// loadNotes are the Planning Notes on the signed-in User's Cycle `cycleID`, newest first.
func loadNotes(ctx context.Context, q db.Querier, cycleID int64) ([]string, error) {
	rows, _ := q.Query(ctx, `SELECT note FROM planning_note WHERE cycle_id = $1 ORDER BY given_at DESC, id DESC`, cycleID)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// lastRun is a Cycle's latest planning Run: its id, 0 when it has none, its status and
// the first Slot it planned from.
type lastRun struct {
	id     int64
	status runs.Status
	first  domain.Slot
}

// loadLastRun is the signed-in User's Cycle `cycleID`'s latest planning Run, its day
// in `zone`.
func loadLastRun(ctx context.Context, q db.Querier, cycleID int64, zone *time.Location) (last lastRun, err error) {
	err = q.QueryRow(ctx, `
		SELECT r.id, r.status, cr.first_on, cr.first_kind FROM cycle_run cr JOIN run r ON r.id = cr.run_id
		WHERE cr.cycle_id = $1 ORDER BY r.id DESC LIMIT 1`, cycleID).Scan(&last.id, &last.status, &last.first.On, &last.first.Kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return lastRun{}, nil
	}
	last.first.On = inZone(last.first.On, zone)
	return last, err
}

// cycleOfRun is the `cycleID` of the signed-in User's Cycle the planning Run `runID`
// plans, and ErrNoCycle when it plans none.
func cycleOfRun(ctx context.Context, q db.Querier, runID int64) (cycleID int64, err error) {
	err = q.QueryRow(ctx, `SELECT cycle_id FROM cycle_run WHERE run_id = $1`, runID).Scan(&cycleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoCycle
	}
	return cycleID, err
}

// cycleOfProposal is the id of the signed-in User's Cycle their Plan Proposal `id` plans,
// and ErrNoProposal when they have no such Plan Proposal.
func cycleOfProposal(ctx context.Context, q db.Querier, id int64) (cycleID int64, err error) {
	err = q.QueryRow(ctx, `SELECT cr.cycle_id FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id WHERE pp.id = $1`, id).Scan(&cycleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoProposal
	}
	return cycleID, err
}

// decide sets the signed-in User's pending Plan Proposal `proposalID` to `status`,
// decided at `at`, and is ErrNoProposal when it isn't pending.
func decide(ctx context.Context, q db.Querier, proposalID int64, status domain.PlanProposalStatus, at time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE plan_proposal SET status = $2, decided_at = $3 WHERE id = $1 AND status = $4`, proposalID, status, at, domain.Pending)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNoProposal
	}
	return err
}

// runOutputs are what a planning Run made, as loadRunOutputs loads them.
type runOutputs struct {
	runID, cycleID int64
	// proposalStatus is its Plan Proposal's, "" when it stored none.
	proposalStatus domain.PlanProposalStatus
	// endedBy is what ended that Plan Proposal when the User didn't decide on it, or nil.
	endedBy *endCause
	// draftNames are the Recipe Drafts its Plan Proposal prepares, in the order stored;
	// pendingDraftIDs their ids while it is pending, in the same order, and none after.
	draftNames      []string
	pendingDraftIDs []int64
}

// loadRunOutputs are what each of the planning Runs `runIDs` of the signed-in User made:
// its Cycle and its Plan Proposal, if any. A Run whose Cycle was dropped has none. Only a
// pending Plan Proposal's Recipe Drafts have ids: a decided one's may be left, but no
// page shows them.
func loadRunOutputs(ctx context.Context, q db.Querier, runIDs []int64) ([]runOutputs, error) {
	rows, _ := q.Query(ctx, `
		SELECT cr.run_id, cr.cycle_id, coalesce(pp.status, ''), pp.ended_by, coalesce(pp.recipe_draft_names, '{}'),
			CASE WHEN pp.status = $2 THEN coalesce(
				(SELECT array_agg(d.id ORDER BY d.id) FROM proposal_recipe_draft d WHERE d.plan_proposal_id = pp.id), '{}')
			ELSE '{}' END
		FROM cycle_run cr LEFT JOIN plan_proposal pp ON pp.run_id = cr.run_id
		WHERE cr.run_id = ANY($1)`, runIDs, domain.Pending)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (m runOutputs, err error) {
		return m, row.Scan(&m.runID, &m.cycleID, &m.proposalStatus, &m.endedBy, &m.draftNames, &m.pendingDraftIDs)
	})
}
