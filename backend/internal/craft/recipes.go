package craft

// Ingredient is one line of a recipe cost.
type Ingredient struct {
	Slug     string
	Quantity int
}

const Workbench = "workbench"

// Recipe is a server-owned crafting definition. Item names live in the catalog.
type Recipe struct {
	RequiredStation string // Empty means available both by hand and at a station.
	Slug            string
	ResultSlug      string
	ResultQuantity  int
	Ingredients     []Ingredient
}

func woodRecipe(slug string, wood, count int) Recipe {
	return Recipe{Slug: slug, ResultSlug: slug, ResultQuantity: count, RequiredStation: Workbench,
		Ingredients: []Ingredient{{Slug: "wood", Quantity: wood}}}
}

func tool(slug string, stone bool) Recipe {
	r := Recipe{Slug: slug, ResultSlug: slug, ResultQuantity: 1, Ingredients: []Ingredient{{Slug: "wood", Quantity: 3}}}
	if stone {
		r.RequiredStation = Workbench
		r.Ingredients = []Ingredient{{Slug: "wood", Quantity: 2}, {Slug: "stone", Quantity: 3}}
		if slug == "stone-hoe" || slug == "stone-shovel" {
			r.Ingredients[1].Quantity = 2
		}
	}
	return r
}

func Recipes() []Recipe {
	return []Recipe{
		{
			Slug:           "chest",
			ResultSlug:     "chest",
			ResultQuantity: 1,
			Ingredients: []Ingredient{
				{Slug: "wood", Quantity: 4},
			},
		},
		{
			Slug:           Workbench,
			ResultSlug:     Workbench,
			ResultQuantity: 1,
			Ingredients:    []Ingredient{{Slug: "wood", Quantity: 4}},
		},
		{Slug: "torch", ResultSlug: "torch", ResultQuantity: 1, Ingredients: []Ingredient{{Slug: "wood", Quantity: 1}}},
		tool("wood-axe", false), tool("wood-pickaxe", false),
		tool("wood-hoe", false), tool("stone-hoe", true), tool("stone-sickle", true), tool("stone-shovel", true),
		tool("stone-axe", true), tool("stone-pickaxe", true),
		woodRecipe("flail", 4, 1), woodRecipe("drying-rack", 6, 1), woodRecipe("threshing-floor", 6, 1),
		{Slug: "straw-bale", ResultSlug: "straw-bale", ResultQuantity: 1, Ingredients: []Ingredient{{Slug: "straw", Quantity: 10}}},
		{Slug: "unbundle-straw", ResultSlug: "straw", ResultQuantity: 10, Ingredients: []Ingredient{{Slug: "straw-bale", Quantity: 1}}},
		woodRecipe("wood-wall", 2, 1),
		woodRecipe("wood-floor", 1, 2),
		woodRecipe("wood-door", 3, 1),
		woodRecipe("wood-post", 2, 1),
		woodRecipe("wood-bridge", 2, 1),
		{
			RequiredStation: Workbench,
			Slug:            "roof-tile",
			ResultSlug:      "roof-tile",
			ResultQuantity:  2,
			Ingredients:     []Ingredient{{Slug: "stone", Quantity: 1}},
		},
		{Slug: "straw-mat", ResultSlug: "straw-mat", ResultQuantity: 1, Ingredients: []Ingredient{{Slug: "wood", Quantity: 2}, {Slug: "flower-0", Quantity: 1}}},
		{Slug: "sleeping-bag", ResultSlug: "sleeping-bag", ResultQuantity: 1, Ingredients: []Ingredient{{Slug: "wood", Quantity: 4}, {Slug: "flower-0", Quantity: 2}}},
		{Slug: "campfire", ResultSlug: "campfire", ResultQuantity: 1, Ingredients: []Ingredient{{Slug: "wood", Quantity: 2}, {Slug: "stone", Quantity: 2}}},
		woodRecipe("chair", 2, 1),
		woodRecipe("bed", 4, 1),
		woodRecipe("soft-bed", 8, 1),
		woodRecipe("royal-bed", 12, 1),
		woodRecipe("window", 3, 1),
		{Slug: "stove", ResultSlug: "stove", ResultQuantity: 1, RequiredStation: Workbench, Ingredients: []Ingredient{{Slug: "wood", Quantity: 2}, {Slug: "stone", Quantity: 6}}},
		woodRecipe("table", 3, 1),
		woodRecipe("wardrobe", 5, 1),
		{Slug: "rug", ResultSlug: "rug", ResultQuantity: 1, RequiredStation: Workbench, Ingredients: []Ingredient{{Slug: "wood", Quantity: 2}, {Slug: "flower-1", Quantity: 1}}},
		woodRecipe("nightstand", 2, 1),
		{Slug: "planter", ResultSlug: "planter", ResultQuantity: 1, RequiredStation: Workbench, Ingredients: []Ingredient{{Slug: "wood", Quantity: 1}, {Slug: "flower-0", Quantity: 1}}},
		{Slug: "painting", ResultSlug: "painting", ResultQuantity: 1, RequiredStation: Workbench, Ingredients: []Ingredient{{Slug: "wood", Quantity: 2}, {Slug: "flower-2", Quantity: 1}}},
	}
}

func Find(slug string) (Recipe, bool) {
	for _, recipe := range Recipes() {
		if recipe.Slug == slug {
			return recipe, true
		}
	}
	return Recipe{}, false
}
