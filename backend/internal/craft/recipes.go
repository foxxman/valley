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
		woodRecipe("wood-wall", 2, 1),
		woodRecipe("wood-floor", 1, 2),
		woodRecipe("wood-door", 3, 1),
		woodRecipe("wood-post", 2, 1),
		{
			RequiredStation: Workbench,
			Slug:            "roof-tile",
			ResultSlug:      "roof-tile",
			ResultQuantity:  2,
			Ingredients:     []Ingredient{{Slug: "stone", Quantity: 1}},
		},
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
