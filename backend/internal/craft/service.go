package craft

import (
	"context"
	"errors"
	"fmt"
	"game/backend/internal/vitals"

	"github.com/jackc/pgx/v5"

	"game/backend/internal/game"
	"game/backend/internal/inventory"
)

var (
	ErrStation            = errors.New("workbench required")
	ErrUnknownRecipe      = errors.New("unknown recipe")
	ErrMissingIngredients = errors.New("missing ingredients")
	ErrBagFull            = errors.New("bag full")
)

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Bags interface {
	Exchange(ctx context.Context, tx pgx.Tx, gameID, playerID string, costs []inventory.Cost, resultSlug string, resultQty int) error
	Changed(ctx context.Context, tx pgx.Tx, gameID, playerID string) (inventory.Inventory, error)
	FindBySlugs(ctx context.Context, slugs []string) ([]inventory.Item, error)
}

type Games interface {
	Find(ctx context.Context, id string) (game.Game, error)
}

// Part is one displayed ingredient or result.
type Part struct {
	Item     inventory.Item
	Quantity int
}

// Listed is a recipe joined with catalog names and icons.
type Listed struct {
	RequiredStation string
	Slug            string
	Result          Part
	Ingredients     []Part
}

type Station struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Stations interface {
	StationNearby(ctx context.Context, tx pgx.Tx, gameID, playerID string, x, y int, kind string) (bool, error)
}

type Service struct {
	Vitals   *vitals.Service
	stations Stations
	pool     txBeginner
	bags     Bags
	games    Games
}

func NewService(pool txBeginner, bags Bags, games Games, stations Stations) *Service {
	return &Service{pool: pool, bags: bags, games: games, stations: stations}
}

func (s *Service) List(ctx context.Context, gameID string) ([]Listed, error) {
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return nil, err
	}
	items, err := s.bags.FindBySlugs(ctx, catalogSlugs())
	if err != nil {
		return nil, err
	}
	bySlug := make(map[string]inventory.Item, len(items))
	for _, item := range items {
		bySlug[item.Slug] = item
	}

	listed := make([]Listed, 0, len(Recipes()))
	for _, recipe := range Recipes() {
		result, ok := bySlug[recipe.ResultSlug]
		if !ok {
			return nil, fmt.Errorf("recipe item %s", recipe.ResultSlug)
		}
		parts := make([]Part, 0, len(recipe.Ingredients))
		for _, ingredient := range recipe.Ingredients {
			item, ok := bySlug[ingredient.Slug]
			if !ok {
				return nil, fmt.Errorf("recipe item %s", ingredient.Slug)
			}
			parts = append(parts, Part{Item: item, Quantity: ingredient.Quantity})
		}
		listed = append(listed, Listed{
			RequiredStation: recipe.RequiredStation, Slug: recipe.Slug,
			Result:      Part{Item: result, Quantity: recipe.ResultQuantity},
			Ingredients: parts,
		})
	}
	return listed, nil
}

// Craft spends the recipe and grants the result.
// The bag is unchanged unless the whole exchange fits.
func (s *Service) Craft(ctx context.Context, gameID, playerID, recipeSlug string, station *Station) (out inventory.Inventory, actionErr error) {
	finish, reserveErr := s.Vitals.Begin(gameID, playerID, 0, .2)
	if reserveErr != nil {
		return inventory.Inventory{}, reserveErr
	}
	defer func() { finish(actionErr == nil) }()
	if _, err := s.games.Find(ctx, gameID); err != nil {
		return inventory.Inventory{}, err
	}
	recipe, ok := Find(recipeSlug)
	if !ok {
		return inventory.Inventory{}, ErrUnknownRecipe
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return inventory.Inventory{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if err := s.checkStation(ctx, tx, gameID, playerID, recipe, station); err != nil {
		return inventory.Inventory{}, err
	}
	costs := make([]inventory.Cost, len(recipe.Ingredients))
	for i, ingredient := range recipe.Ingredients {
		costs[i] = inventory.Cost{Slug: ingredient.Slug, Quantity: ingredient.Quantity}
	}
	if err := s.bags.Exchange(ctx, tx, gameID, playerID, costs, recipe.ResultSlug, recipe.ResultQuantity); err != nil {
		if errors.Is(err, inventory.ErrBagFull) {
			return inventory.Inventory{}, ErrBagFull
		}
		if errors.Is(err, inventory.ErrShort) {
			return inventory.Inventory{}, ErrMissingIngredients
		}
		return inventory.Inventory{}, err
	}

	bag, err := s.bags.Changed(ctx, tx, gameID, playerID)
	if err != nil {
		return inventory.Inventory{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return inventory.Inventory{}, err
	}
	return bag, nil
}

func catalogSlugs() []string {
	seen := map[string]struct{}{}
	slugs := []string{}
	add := func(slug string) {
		if _, ok := seen[slug]; ok {
			return
		}
		seen[slug] = struct{}{}
		slugs = append(slugs, slug)
	}
	for _, recipe := range Recipes() {
		add(recipe.ResultSlug)
		for _, ingredient := range recipe.Ingredients {
			add(ingredient.Slug)
		}
	}
	return slugs
}

// Never trust the menu selected by the client. A station-only recipe must
// match an actual adjacent feature before the bag is touched.
func (s *Service) checkStation(ctx context.Context, tx pgx.Tx, gameID, playerID string, recipe Recipe, station *Station) error {
	if station == nil {
		if recipe.RequiredStation != "" {
			return ErrStation
		}
		return nil
	}
	if recipe.RequiredStation != "" && recipe.RequiredStation != Workbench {
		return ErrStation
	}
	ok, err := s.stations.StationNearby(ctx, tx, gameID, playerID, station.X, station.Y, Workbench)
	if err != nil {
		return err
	}
	if !ok {
		return ErrStation
	}
	return nil
}
