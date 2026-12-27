import type { MapErrorCode } from './types';

export const mapErrorMessage: Record<MapErrorCode, string> = {
  game_not_found: 'Игра не найдена',
  unauthorized: 'Нужно войти снова',
  placement_blocked: 'Клетка занята. Выберите другую',
  chest_not_empty: 'Сначала освободите сундук',
  roof_changed: 'Комната изменилась. Проверьте форму и стоимость крыши',
  roof_open: 'Выберите клетку внутри замкнутой комнаты',
  roof_large: 'До 256 клеток внутри, не более 45 по каждой стороне',
  roof_door: 'Для крыши нужна дверь',
  roof_materials: 'Недостаточно черепицы',
  roof_unsupported: 'Добавьте опоры в отмеченных местах',
  roof_covered: 'Комната уже накрыта',
  missing_item: 'Предмета больше нет в ячейке',
  already_taken: 'Здесь уже ничего нет',
  need_rest: 'Нужно отдохнуть или завершить отдых',
  bag_full: 'Рюкзак полон',
  not_in_reach: 'Слишком далеко',
  invalid_kind: 'Неизвестный объект',
  unknown: 'Не получилось загрузить карту',
};
