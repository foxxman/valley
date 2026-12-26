import type { MapErrorCode } from './types';

export const mapErrorMessage: Record<MapErrorCode, string> = {
  game_not_found: 'Игра не найдена',
  unauthorized: 'Нужно войти снова',
  placement_blocked: 'Клетка занята. Выберите другую',
  missing_item: 'Предмета больше нет в ячейке',
  already_taken: 'Здесь уже ничего нет',
  bag_full: 'Рюкзак полон',
  not_in_reach: 'Слишком далеко',
  invalid_kind: 'Неизвестный объект',
  unknown: 'Не получилось загрузить карту',
};
