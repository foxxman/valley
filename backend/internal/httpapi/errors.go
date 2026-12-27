package httpapi

import (
	"encoding/json"
	"errors"
	"game/backend/internal/vitals"
	"log/slog"
	"net/http"

	"game/backend/internal/auth"
	"game/backend/internal/craft"
	"game/backend/internal/game"
	"game/backend/internal/gather"
	"game/backend/internal/inventory"
	"game/backend/internal/mapstate"
)

type apiFailure struct {
	status int
	code   string
}

var serviceFailures = map[error]apiFailure{
	vitals.ErrTired:             {409, "need_rest"},
	gather.ErrRoofChanged:       {status: 409, code: "roof_changed"},
	gather.ErrRoofCovered:       {status: 409, code: "roof_covered"},
	gather.ErrRoofUnsupported:   {status: 409, code: "roof_unsupported"},
	gather.ErrRoofMaterials:     {status: 409, code: "roof_materials"},
	gather.ErrRoofDoor:          {status: 409, code: "roof_door"},
	gather.ErrRoofLarge:         {status: 409, code: "roof_large"},
	gather.ErrRoofOpen:          {status: 409, code: "roof_open"},
	auth.ErrInvalidLogin:        {status: http.StatusBadRequest, code: "invalid_login"},
	auth.ErrInvalidPassword:     {status: http.StatusBadRequest, code: "invalid_password"},
	auth.ErrLoginTaken:          {status: http.StatusConflict, code: "login_taken"},
	auth.ErrInvalidCredentials:  {status: http.StatusUnauthorized, code: "invalid_credentials"},
	auth.ErrUnauthorized:        {status: http.StatusUnauthorized, code: "unauthorized"},
	game.ErrInvalidName:         {status: http.StatusBadRequest, code: "invalid_name"},
	game.ErrInvalidSeed:         {status: http.StatusBadRequest, code: "invalid_seed"},
	game.ErrNotFound:            {status: http.StatusNotFound, code: "game_not_found"},
	game.ErrForbidden:           {status: http.StatusForbidden, code: "forbidden"},
	gather.ErrInvalidKind:       {status: http.StatusBadRequest, code: "invalid_kind"},
	gather.ErrNotInReach:        {status: http.StatusBadRequest, code: "not_in_reach"},
	gather.ErrAlreadyTaken:      {status: http.StatusConflict, code: "already_taken"},
	mapstate.ErrChestNotEmpty:   {status: 409, code: "chest_not_empty"},
	inventory.ErrChestMissing:   {status: 404, code: "chest_missing"},
	inventory.ErrSlotChanged:    {status: 409, code: "slot_changed"},
	inventory.ErrBagFull:        {status: 409, code: "storage_full"},
	gather.ErrBlocked:           {status: http.StatusConflict, code: "placement_blocked"},
	gather.ErrMissingItem:       {status: http.StatusConflict, code: "missing_item"},
	gather.ErrBagFull:           {status: http.StatusConflict, code: "bag_full"},
	craft.ErrStation:            {status: 409, code: "station_required"},
	craft.ErrUnknownRecipe:      {status: http.StatusBadRequest, code: "unknown_recipe"},
	craft.ErrMissingIngredients: {status: http.StatusConflict, code: "missing_ingredients"},
	craft.ErrBagFull:            {status: http.StatusConflict, code: "bag_full"},
}

var errorMessage = map[string]string{
	"need_rest":           "Нужно отдохнуть или завершить отдых",
	"roof_changed":        "Комната изменилась. Проверьте форму и стоимость крыши",
	"roof_covered":        "Комната уже накрыта",
	"roof_unsupported":    "Добавьте опоры в отмеченных местах",
	"roof_materials":      "Недостаточно черепицы",
	"roof_door":           "Для крыши нужна дверь",
	"roof_large":          "До 256 клеток внутри, не более 45 по каждой стороне",
	"roof_open":           "Выберите клетку внутри замкнутой комнаты",
	"chest_not_empty":     "Сначала освободите сундук",
	"invalid_body":        "Некорректный запрос",
	"invalid_login":       "Логин: 3–24 символа, латиница, цифры и подчёркивание",
	"invalid_password":    "Пароль должен быть не короче 8 символов",
	"login_taken":         "Этот логин уже занят",
	"invalid_credentials": "Неверный логин или пароль",
	"unauthorized":        "Нужно войти снова",
	"invalid_name":        "Название: от 1 до 40 символов",
	"invalid_seed":        "Сид: целое число от 0 до 4 294 967 295",
	"game_not_found":      "Игра не найдена",
	"forbidden":           "Менять название может только владелец",
	"invalid_kind":        "Неизвестный объект",
	"not_in_reach":        "Слишком далеко",
	"already_taken":       "Здесь уже ничего нет",
	"storage_full":        "Недостаточно места",
	"chest_missing":       "Здесь нет сундука",
	"slot_changed":        "Содержимое ячейки изменилось",
	"placement_blocked":   "Клетка занята",
	"missing_item":        "Предмета больше нет в этой ячейке",
	"bag_full":            "Рюкзак полон",
	"station_required":    "Подойдите к верстаку",
	"unknown_recipe":      "Неизвестный рецепт",
	"missing_ingredients": "Не хватает ингредиентов",
	"internal":            "Внутренняя ошибка",
}

type errorBody struct {
	Error struct {
		Code    string `json:"code" example:"invalid_login"`
		Message string `json:"message" example:"Логин: 3–24 символа, латиница, цифры и подчёркивание"`
	} `json:"error"`
} //@name errorResponse

func writeError(w http.ResponseWriter, status int, code string) {
	message, ok := errorMessage[code]
	if !ok {
		message = errorMessage["internal"]
	}
	body := errorBody{}
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	for sentinel, failure := range serviceFailures {
		if errors.Is(err, sentinel) {
			writeError(w, failure.status, failure.code)
			return
		}
	}
	slog.Default().Error("unhandled request error",
		"err", err,
		"method", r.Method,
		"path", r.URL.Path,
	)
	writeError(w, http.StatusInternalServerError, "internal")
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
