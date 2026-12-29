// Package profile is the User's Profile: their Language, chosen at their first sign-in
// and changeable until they have written a Food Term (ADR-0015), the time of day of each
// kind of Slot, their Targets, their Meal Out estimate, their Dietary Restrictions, the
// appliances they own, and their Planning Brief.
package profile

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/db"
	"github.com/simopzz/dandori/internal/domain"
)

// ErrLanguageStays is a change of Language once the User has written a Food Term.
var ErrLanguageStays = errors.New("the User has written Food Terms in the Language, so it stays")

// ErrParseRunGoing is a change of Language while a parse Run is going, whose Recipe Draft
// would arrive in the Language left.
var ErrParseRunGoing = errors.New("a parse Run is going in the Language, so it stays")

// HasCycle reports whether the signed-in User has a Cycle. The planning feature, which
// depends on this one, reads it, and app wires it.
type HasCycle func(ctx context.Context, q db.Querier) (bool, error)

type Service struct {
	pool     *pgxpool.Pool
	clock    clock.Clock
	hasCycle HasCycle
}

func New(pool *pgxpool.Pool, c clock.Clock, hasCycle HasCycle) *Service {
	return &Service{pool: pool, clock: c, hasCycle: hasCycle}
}

// Language's `ok` is false until the User chooses one.
func (s *Service) Language(ctx context.Context) (l domain.Language, ok bool, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		l, ok, err = loadLanguage(ctx, tx)
		return err
	})
	return l, ok, err
}

// The User has a SlotTimesChange once they have chosen their Language.
func (s *Service) SlotTimesChange(ctx context.Context) (domain.SlotTimesChange, error) {
	return db.ValueAsUser(ctx, s.pool, func(tx pgx.Tx) (domain.SlotTimesChange, error) { return LoadSlotTimesChange(ctx, tx) })
}

// SlotTimesChangeWaits reports whether a change waits for the next day: once the User has
// a Cycle, whose Slots of today keep their times. Before, nothing is planned, and a
// change applies at once.
func (s *Service) SlotTimesChangeWaits(ctx context.Context) (bool, error) {
	return db.ValueAsUser(ctx, s.pool, func(tx pgx.Tx) (bool, error) { return s.hasCycle(ctx, tx) })
}

// SetSlotTimes saves from tomorrow when `changeWaits`. With a field refused it saves
// nothing and is each problem.
func (s *Service) SetSlotTimes(ctx context.Context, typed map[string]string) (t domain.SlotTimes, changeWaits bool, problems map[string]domain.Problem, err error) {
	t, problems = domain.ParseSlotTimes(typed)
	if len(problems) > 0 {
		return t, false, problems, nil
	}
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if changeWaits, err = s.hasCycle(ctx, tx); err != nil {
			return err
		}
		return saveSlotTimes(ctx, tx, t, s.clock.Now(), !changeWaits)
	})
	return t, changeWaits, nil, err
}

// Targets is only the tolerance until the User saves theirs (Targets.Saved).
func (s *Service) Targets(ctx context.Context) (domain.Targets, error) {
	return db.ValueAsUser(ctx, s.pool, func(tx pgx.Tx) (domain.Targets, error) { return LoadTargets(ctx, tx) })
}

// With a field refused, SetTargets saves nothing and is the problem with each.
func (s *Service) SetTargets(ctx context.Context, typed map[string]string) (domain.Targets, map[string]domain.Problem, error) {
	t, problems := domain.ParseTargets(typed)
	if len(problems) > 0 {
		return t, problems, nil
	}
	return t, nil, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return saveTargets(ctx, tx, t) })
}

// With a field refused, SetMealOutEstimate saves nothing and is the problem with each.
func (s *Service) SetMealOutEstimate(ctx context.Context, typed map[string]string) (domain.Nutrition, map[string]domain.Problem, error) {
	n, problems := domain.ParseMealOut(typed)
	if len(problems) > 0 {
		return n, problems, nil
	}
	return n, nil, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return saveMealOutEstimate(ctx, tx, n) })
}

// SetDietaryRestrictions normalises each, and is what it saved. Either may be empty.
func (s *Service) SetDietaryRestrictions(ctx context.Context, typedExclusions, typedAllergies string) (exclusions, allergies []string, err error) {
	exclusions, allergies = domain.NormaliseFoods(typedExclusions), domain.NormaliseFoods(typedAllergies)
	return exclusions, allergies, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return saveDietaryRestrictions(ctx, tx, exclusions, allergies) })
}

// PlanningBrief is empty until the User writes one.
func (s *Service) PlanningBrief(ctx context.Context) (string, error) {
	return db.ValueAsUser(ctx, s.pool, func(tx pgx.Tx) (string, error) { return loadPlanningBrief(ctx, tx) })
}

// SetPlanningBrief is what it saved: each line ending in a bare newline, and the whole
// trimmed of the blank space around it, so a blank Planning Brief is empty.
func (s *Service) SetPlanningBrief(ctx context.Context, typed string) (string, error) {
	brief := strings.TrimSpace(strings.ReplaceAll(typed, "\r\n", "\n"))
	return brief, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return savePlanningBrief(ctx, tx, brief) })
}

// SetAppliances is what it saved: a note on a kind left unticked is dropped.
func (s *Service) SetAppliances(ctx context.Context, ticked []string, notes map[domain.ApplianceKind]string) (domain.Appliances, error) {
	owned := domain.ParseAppliances(ticked, notes)
	return owned, db.AsUser(ctx, s.pool, func(tx pgx.Tx) error { return saveAppliances(ctx, tx, owned) })
}

// LanguageStays is whether SetLanguage would refuse another Language for good.
func (s *Service) LanguageStays(ctx context.Context) (stays bool, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		terms, err := loadFoodTerms(ctx, tx)
		stays = !domain.LanguageCanChange(terms)
		return err
	})
	return stays, err
}

// SetLanguage is ErrLanguageStays once the User has written a Food Term, and
// ErrParseRunGoing while a parse Run is going.
func (s *Service) SetLanguage(ctx context.Context, l domain.Language) error {
	return db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		current, chosen, err := loadLanguage(ctx, tx)
		if err != nil {
			return err
		}
		if chosen && current != l {
			terms, err := loadFoodTerms(ctx, tx)
			if err != nil {
				return err
			}
			if !domain.LanguageCanChange(terms) {
				return ErrLanguageStays
			}
			parsing, err := countParseRunsGoing(ctx, tx)
			if err != nil {
				return err
			}
			if parsing > 0 {
				return ErrParseRunGoing
			}
		}
		return saveLanguage(ctx, tx, l)
	})
}

// Profile is read at once.
func (s *Service) Profile(ctx context.Context) (p domain.Profile, err error) {
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) (err error) {
		if p.Language, _, err = loadLanguage(ctx, tx); err != nil {
			return err
		}
		if p.SlotTimes, err = LoadSlotTimesChange(ctx, tx); err != nil {
			return err
		}
		if p.Targets, err = LoadTargets(ctx, tx); err != nil {
			return err
		}
		if p.MealOutEstimate, err = loadMealOutEstimate(ctx, tx); err != nil {
			return err
		}
		if p.Exclusions, p.Allergies, err = loadDietaryRestrictions(ctx, tx); err != nil {
			return err
		}
		p.Appliances, err = loadAppliances(ctx, tx)
		return err
	})
	return p, err
}
