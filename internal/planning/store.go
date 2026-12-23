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

// lockPlanning lasts until the transaction ends, so opening, dropping and planning a
// User's Cycles each wait their turn. A hash collision with another User only makes the
// two wait on each other.
func lockPlanning(ctx context.Context, q db.Querier) error {
	_, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('planning'), hashtext(current_user_id()::text))`)
	return err
}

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

// loadCycles' Cycles are in the order of their Deliveries, each lasting Until the next
// one's Delivery arrives. It has no WHERE on purpose: run in db.AsUser, row-level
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

func saveCycle(ctx context.Context, q db.Querier, c domain.Cycle) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO cycle (delivery_on, window_from, window_to, ends_on) VALUES ($1, $2, $3, $4) RETURNING id`,
		c.Delivery.On.Format(time.DateOnly), c.Delivery.From.String(), c.Delivery.To.String(), c.Ends.Format(time.DateOnly)).Scan(&id)
	return id, err
}

func deleteCycle(ctx context.Context, q db.Querier, id int64) error {
	_, err := q.Exec(ctx, `DELETE FROM cycle WHERE id = $1`, id)
	return err
}

func markNeedsProposal(ctx context.Context, q db.Querier, cycleID int64, at time.Time) error {
	_, err := q.Exec(ctx, `UPDATE cycle SET needs_proposal_since = $2 WHERE id = $1`, cycleID, at)
	return err
}

// clearNeedsProposal leaves the mark if it was set after the Plan Proposal's Run started.
// At the same time counts as before: start refuses a Run told the kitchen before.
func clearNeedsProposal(ctx context.Context, q db.Querier, proposalID int64) error {
	_, err := q.Exec(ctx, `
		UPDATE cycle c SET needs_proposal_since = NULL
		FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id JOIN run r ON r.id = cr.run_id
		WHERE pp.id = $1 AND c.id = cr.cycle_id AND c.needs_proposal_since <= r.started_at`, proposalID)
	return err
}

// markOrdered fixes the Grocery List as `lines` too, unless the Delivery is marked
// ordered already.
func markOrdered(ctx context.Context, q db.Querier, cycleID int64, at time.Time, lines []domain.GroceryLine) error {
	tag, err := q.Exec(ctx, `UPDATE cycle SET ordered_at = $2 WHERE id = $1 AND ordered_at IS NULL`, cycleID, at)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return saveGroceryLines(ctx, q, cycleID, lines)
}

// putAway fixes the Grocery List as `lines` only if the Delivery wasn't marked ordered.
// It is false, writing nothing, if it was put away already.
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

func saveGroceryLines(ctx context.Context, q db.Querier, cycleID int64, lines []domain.GroceryLine) error {
	for _, l := range lines {
		_, err := q.Exec(ctx, `INSERT INTO grocery_line (cycle_id, ingredient_id, unit, quantity) VALUES ($1, $2, $3, $4)`,
			cycleID, l.Ingredient.ID, l.Ingredient.Unit, l.Quantity.Number())
		if err != nil {
			return err
		}
	}
	return nil
}

func undoOrdered(ctx context.Context, q db.Querier, cycleID int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM grocery_line WHERE cycle_id = $1`, cycleID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `UPDATE cycle SET ordered_at = NULL WHERE id = $1`, cycleID)
	return err
}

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

// planningBusy counts every Cycle of the User's, leaving out the Run `except`.
func planningBusy(ctx context.Context, q db.Querier, except int64) (busy bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM run WHERE kind = $1 AND status = $2 AND id <> $3)
			OR EXISTS (SELECT 1 FROM plan_proposal WHERE status = $4)`,
		planningKind, runs.Going, except, domain.Pending).Scan(&busy)
	return busy, err
}

func busyCycles(ctx context.Context, q db.Querier) ([]int64, error) {
	rows, _ := q.Query(ctx, `
		SELECT DISTINCT cr.cycle_id FROM cycle_run cr JOIN run r ON r.id = cr.run_id
		LEFT JOIN plan_proposal pp ON pp.run_id = cr.run_id
		WHERE r.status = $1 OR pp.status = $2`, runs.Going, domain.Pending)
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// loadProposalStanding's `latest` is that of the Cycle's latest Run, "" when it left no
// Plan Proposal.
func loadProposalStanding(ctx context.Context, q db.Querier, cycleID int64) (latest domain.PlanProposalStatus, approvedAny bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT coalesce((array_agg(pp.status ORDER BY cr.run_id DESC))[1], ''), coalesce(bool_or(pp.status = $2), false)
		FROM cycle_run cr LEFT JOIN plan_proposal pp ON pp.run_id = cr.run_id
		WHERE cr.cycle_id = $1`, cycleID, domain.Approved).Scan(&latest, &approvedAny)
	return latest, approvedAny, err
}

// endPendingProposal's `status` is Rejected or Replaced. It is whether the Cycle had a
// Plan Proposal pending.
func endPendingProposal(ctx context.Context, q db.Querier, cycleID int64, status domain.PlanProposalStatus, why endCause, at time.Time) (ended bool, err error) {
	tag, err := q.Exec(ctx, `
		UPDATE plan_proposal pp SET status = $2, decided_at = $3, ended_by = $4
		FROM cycle_run cr WHERE cr.run_id = pp.run_id AND cr.cycle_id = $1 AND pp.status = $5`,
		cycleID, status, at, why, domain.Pending)
	return tag.RowsAffected() > 0, err
}

func saveCycleRun(ctx context.Context, q db.Querier, runID, cycleID int64, first domain.Slot) error {
	_, err := q.Exec(ctx, `INSERT INTO cycle_run (run_id, cycle_id, first_on, first_kind) VALUES ($1, $2, $3, $4)`,
		runID, cycleID, first.On.Format(time.DateOnly), first.Kind)
	return err
}

func goingRunID(ctx context.Context, q db.Querier, cycleID int64) (runID int64, err error) {
	err = q.QueryRow(ctx, `
		SELECT coalesce(max(r.id), 0) FROM cycle_run cr JOIN run r ON r.id = cr.run_id
		WHERE cr.cycle_id = $1 AND r.status = $2`, cycleID, runs.Going).Scan(&runID)
	return runID, err
}

// saveProposal stores the Plan Proposal as the Run is stored succeeded: a Run cancelled
// meanwhile never stores it, and the unique index keeps a second one from pending. One
// stored after its Cycle closed is rejected once its Delivery is taken as arrived.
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
		INSERT INTO plan_proposal (run_id, status, summary, targets, misses, days, recipe_draft_names, last_on, last_kind)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		runID, domain.Pending, summary, targets, misses, v.Days, names, last.On.Format(time.DateOnly), last.Kind).Scan(&proposalID)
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
		var unit *domain.Unit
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
			ingredient, unit, quantity = &ps.Ingredient.ID, &ps.Ingredient.Unit, &q
		}
		on, kind := day(&ps.Slot)
		var sessionID int64
		err := q.QueryRow(ctx, `
			INSERT INTO prep_session (plan_proposal_id, prepared_on, prepared_kind, recipe_id, draft_id, size, ingredient_id, unit, quantity)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			proposalID, on, kind, recipe, draft, size, ingredient, unit, quantity).Scan(&sessionID)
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
		_, err := q.Exec(ctx, `INSERT INTO freezer_split (plan_proposal_id, position, ingredient_id, unit, quantity) VALUES ($1, $2, $3, $4, $5)`,
			proposalID, i, fs.Ingredient.ID, fs.Ingredient.Unit, fs.Quantity.Number())
		if err != nil {
			return err
		}
	}
	return nil
}

// Planning gets a domain.Plan only through resolver, so each Prep Session has its Recipe
// and Ingredient. Its Ingredients are in name order.
type resolver struct {
	library     []domain.Recipe
	ingredients []domain.Ingredient
}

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
const proposalColumns = `pp.id, pp.status, pp.summary, cr.first_on, cr.first_kind, pp.last_on, pp.last_kind, pp.targets, pp.misses, pp.days, pp.decided_at`

// scanProposal leaves out the Plan.
func scanProposal(row pgx.Row, zone *time.Location) (p domain.PlanProposal, err error) {
	var decided *time.Time
	err = row.Scan(&p.ID, &p.Status, &p.Summary, &p.FirstSlot.On, &p.FirstSlot.Kind, &p.LastSlot.On, &p.LastSlot.Kind, &p.Targets, &p.Verdict.Misses, &p.Verdict.Days, &decided)
	if err != nil {
		return p, err
	}
	if decided != nil {
		p.DecidedAt = *decided
	}
	p.FirstSlot.On, p.LastSlot.On = inZone(p.FirstSlot.On, zone), inZone(p.LastSlot.On, zone)
	for i := range p.Verdict.Days {
		p.Verdict.Days[i].On = inZone(p.Verdict.Days[i].On, zone)
	}
	return p, nil
}

// loadPendingProposal is nil when the Cycle has none pending.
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
	var recipeDrafts []recipes.ProposalRecipeDraft
	p.Plan, recipeDrafts, err = loadPlanWithRecipeDrafts(ctx, q, p.ID, r, l, zone)
	return &p, recipeDrafts, err
}

func loadPlanWithRecipeDrafts(ctx context.Context, q db.Querier, proposalID int64, r resolver, l domain.Language, zone *time.Location) (domain.Plan, []recipes.ProposalRecipeDraft, error) {
	stored, err := loadRecipeDrafts(ctx, q, proposalID)
	if err != nil {
		return domain.Plan{}, nil, err
	}
	recipeDrafts, err := readRecipeDrafts(l, r.ingredients, stored)
	if err != nil {
		return domain.Plan{}, nil, err
	}
	plan, err := loadPlan(ctx, q, proposalID, r, zone, recipeDrafts...)
	return plan, recipeDrafts, err
}

// loadRejectedPlan is the Plan the User rejected, or is rejecting, since they last
// approved one for the Cycle, empty for none: a planning Run starting finds one pending
// only then. A Plan Proposal replaced since doesn't undo a rejection.
func loadRejectedPlan(ctx context.Context, q db.Querier, cycleID int64, r resolver, l domain.Language, zone *time.Location) (domain.Plan, error) {
	var proposalID int64
	var status domain.PlanProposalStatus
	err := q.QueryRow(ctx, `
		SELECT pp.id, pp.status FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id
		WHERE cr.cycle_id = $1 AND pp.status <> $2 ORDER BY pp.id DESC LIMIT 1`, cycleID, domain.Replaced).Scan(&proposalID, &status)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && status == domain.Approved {
		return domain.Plan{}, nil
	}
	if err != nil {
		return domain.Plan{}, err
	}
	plan, _, err := loadPlanWithRecipeDrafts(ctx, q, proposalID, r, l, zone)
	return plan, err
}

// loadApprovedProposals are of any Cycle, oldest first: those planning a Slot on or after
// `from`, filled or not, with the Cycle each plans in the same order.
func loadApprovedProposals(ctx context.Context, q db.Querier, from time.Time, r resolver, zone *time.Location) (approved []domain.PlanProposal, cycleIDs []int64, err error) {
	rows, err := q.Query(ctx, `
		SELECT pp.id, cr.cycle_id FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id
		WHERE pp.status = $1 AND pp.last_on >= $2 ORDER BY pp.id`, domain.Approved, from.Format(time.DateOnly))
	if err != nil {
		return nil, nil, err
	}
	var proposalID, cycleID int64
	var ids []int64
	if _, err := pgx.ForEachRow(rows, []any{&proposalID, &cycleID}, func() error {
		ids, cycleIDs = append(ids, proposalID), append(cycleIDs, cycleID)
		return nil
	}); err != nil {
		return nil, nil, err
	}
	for _, proposalID := range ids {
		p, err := scanProposal(q.QueryRow(ctx, `
			SELECT `+proposalColumns+` FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id WHERE pp.id = $1`, proposalID), zone)
		if err != nil {
			return nil, nil, err
		}
		if p.Plan, err = loadPlan(ctx, q, proposalID, r, zone); err != nil {
			return nil, nil, err
		}
		approved = append(approved, p)
	}
	return approved, cycleIDs, nil
}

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

func loadPlanningStatus(ctx context.Context, q db.Querier, cycleID int64) (pending, going, planned, failed bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT coalesce(bool_or(pp.status = $2), false), coalesce(bool_or(r.status = $3), false),
			coalesce(bool_or(pp.status = $4), false), coalesce((array_agg(r.status ORDER BY r.id DESC))[1] = $5, false)
		FROM cycle_run cr JOIN run r ON r.id = cr.run_id LEFT JOIN plan_proposal pp ON pp.run_id = r.id
		WHERE cr.cycle_id = $1`, cycleID, domain.Pending, runs.Going, domain.Approved, runs.Failed).Scan(&pending, &going, &planned, &failed)
	return pending, going, planned, failed, err
}

func hasPlan(ctx context.Context, q db.Querier, cycleID int64) (planned bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id
			WHERE cr.cycle_id = $1 AND pp.status = $2)`, cycleID, domain.Approved).Scan(&planned)
	return planned, err
}

// cycleOfPending is ErrNoProposal unless `proposalID` is pending.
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

// The profile feature, which this one depends on, reads HasCycle, and app wires it.
func HasCycle(ctx context.Context, q db.Querier) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cycle)`).Scan(&exists)
	return exists, err
}

func prepareAccepted(ctx context.Context, q db.Querier, draftID, recipeID int64) error {
	_, err := q.Exec(ctx, `UPDATE prep_session SET recipe_id = $2, draft_id = NULL WHERE draft_id = $1`, draftID, recipeID)
	return err
}

// pendingProposalID is ErrNoProposal when the User has none pending.
func pendingProposalID(ctx context.Context, q db.Querier) (proposalID int64, err error) {
	err = q.QueryRow(ctx, `SELECT id FROM plan_proposal WHERE status = $1`, domain.Pending).Scan(&proposalID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoProposal
	}
	return proposalID, err
}

// storedRecipeDraft's `doc` is the Recipe as draft_recipe took it.
type storedRecipeDraft struct {
	id  int64
	doc []byte
}

func saveRecipeDraft(ctx context.Context, q db.Querier, proposalID int64, doc []byte) (id int64, err error) {
	err = q.QueryRow(ctx, `INSERT INTO proposal_recipe_draft (plan_proposal_id, document) VALUES ($1, $2) RETURNING id`,
		proposalID, doc).Scan(&id)
	return id, err
}

func loadRecipeDrafts(ctx context.Context, q db.Querier, proposalID int64) ([]storedRecipeDraft, error) {
	rows, _ := q.Query(ctx, `SELECT id, document FROM proposal_recipe_draft WHERE plan_proposal_id = $1 ORDER BY id`, proposalID)
	return pgx.CollectRows(rows, scanRecipeDraft)
}

// deleteRecipeDrafts is those it deleted, in the order drafted.
func deleteRecipeDrafts(ctx context.Context, q db.Querier, proposalID int64) ([]storedRecipeDraft, error) {
	rows, _ := q.Query(ctx, `
		WITH deleted AS (DELETE FROM proposal_recipe_draft WHERE plan_proposal_id = $1 RETURNING id, document)
		SELECT id, document FROM deleted ORDER BY id`, proposalID)
	return pgx.CollectRows(rows, scanRecipeDraft)
}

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

func scanRecipeDraft(row pgx.CollectableRow) (d storedRecipeDraft, err error) {
	return d, row.Scan(&d.id, &d.doc)
}

func inZone(d time.Time, zone *time.Location) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, zone)
}

// saveNote's `proposalID`, if any, is the Plan Proposal the note rejects.
func saveNote(ctx context.Context, q db.Querier, cycleID int64, note string, at time.Time, proposalID *int64) error {
	_, err := q.Exec(ctx, `INSERT INTO planning_note (cycle_id, note, given_at, plan_proposal_id) VALUES ($1, $2, $3, $4)`,
		cycleID, note, at, proposalID)
	return err
}

func loadNotes(ctx context.Context, q db.Querier, cycleID int64) ([]string, error) {
	rows, _ := q.Query(ctx, `SELECT note FROM planning_note WHERE cycle_id = $1 ORDER BY given_at DESC, id DESC`, cycleID)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// lastRun's id is 0 when the Cycle has none.
type lastRun struct {
	id     int64
	status runs.Status
	first  domain.Slot
}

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

// cycleOfRun is ErrNoCycle when `runID` plans none.
func cycleOfRun(ctx context.Context, q db.Querier, runID int64) (cycleID int64, err error) {
	err = q.QueryRow(ctx, `SELECT cycle_id FROM cycle_run WHERE run_id = $1`, runID).Scan(&cycleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoCycle
	}
	return cycleID, err
}

// cycleOfProposal is ErrNoProposal when the User has no such Plan Proposal.
func cycleOfProposal(ctx context.Context, q db.Querier, id int64) (cycleID int64, err error) {
	err = q.QueryRow(ctx, `SELECT cr.cycle_id FROM plan_proposal pp JOIN cycle_run cr ON cr.run_id = pp.run_id WHERE pp.id = $1`, id).Scan(&cycleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoProposal
	}
	return cycleID, err
}

// cycleOfPrepSession is ErrNoPrepSession when the User has no such Prep Session.
func cycleOfPrepSession(ctx context.Context, q db.Querier, id int64) (cycleID int64, err error) {
	err = q.QueryRow(ctx, `
		SELECT cr.cycle_id FROM prep_session s JOIN plan_proposal pp ON pp.id = s.plan_proposal_id
		JOIN cycle_run cr ON cr.run_id = pp.run_id WHERE s.id = $1`, id).Scan(&cycleID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoPrepSession
	}
	return cycleID, err
}

// decide is ErrNoProposal unless `proposalID` is pending.
func decide(ctx context.Context, q db.Querier, proposalID int64, status domain.PlanProposalStatus, at time.Time) error {
	tag, err := q.Exec(ctx, `UPDATE plan_proposal SET status = $2, decided_at = $3 WHERE id = $1 AND status = $4`, proposalID, status, at, domain.Pending)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNoProposal
	}
	return err
}

type runOutputs struct {
	runID, cycleID int64
	// proposalStatus is "" when the Run stored none.
	proposalStatus domain.PlanProposalStatus
	// endedBy is what ended that Plan Proposal when the User didn't decide on it, or nil.
	endedBy *endCause
	// pendingDraftIDs are set only while the Plan Proposal is pending.
	draftNames      []string
	pendingDraftIDs []int64
}

// A Run whose Cycle was dropped has no outputs. Only a pending Plan Proposal's Recipe
// Drafts have ids: a decided one's may be left, but no page shows them.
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
