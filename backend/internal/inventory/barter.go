package inventory

import (
	"context"
	"errors"
)

type Offer map[string]int

var ErrStaleTrade = errors.New("trade changed")

// Settle locks both bags in canonical order. The unique receipt and both
// changes commit together, so replay can never apply a transfer twice.
func (r *Repository) Settle(ctx context.Context, game, id string, users [2]string, versions [2]int64, offers [2]Offer) (bags [2]Inventory, err error) {
	if users[0] == users[1] || len(offers[0])+len(offers[1]) == 0 {
		return bags, ErrShort
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return bags, err
	}
	defer tx.Rollback(context.Background())
	order := users
	if order[0] > order[1] {
		order[0], order[1] = order[1], order[0]
	}
	for _, u := range order {
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))", game, u); err != nil {
			return bags, err
		}
	}
	var before, after [2][]Slot
	catalog := map[string]Item{}
	for i, u := range users {
		v, e := bagVersion(ctx, tx, game, u)
		if e != nil {
			return bags, e
		}
		if v != versions[i] {
			return bags, ErrStaleTrade
		}
		before[i], err = listSlots(ctx, tx, game, u, true)
		if err != nil {
			return bags, err
		}
		for _, s := range before[i] {
			catalog[s.Item.Slug] = s.Item
		}
		var costs []Cost
		for k, n := range offers[i] {
			if n <= 0 || offers[1-i][k] != 0 {
				return bags, ErrShort
			}
			costs = append(costs, Cost{k, n})
		}
		after[i], err = planBagChange(before[i], costs, Item{}, 0)
		if err != nil {
			return bags, err
		}
	}
	for i, u := range users {
		for k, n := range offers[1-i] {
			after[i], err = planExchange(after[i], nil, catalog[k], n)
			if err != nil {
				return bags, err
			}
		}
		if err = applyExchange(ctx, tx, game, u, before[i], after[i]); err != nil {
			return bags, err
		}
		bags[i], err = versionedBag(ctx, tx, game, u, after[i])
		if err != nil {
			return bags, err
		}
	}
	_, err = tx.Exec(ctx, "INSERT INTO trades(id,game_id,participants,offers) VALUES ($1,$2,ARRAY[$3::uuid,$4::uuid],$5)", id, game, users[0], users[1], offers)
	if err != nil {
		return bags, err
	}
	return bags, tx.Commit(ctx)
}
