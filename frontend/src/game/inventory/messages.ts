import type { InventoryErrorCode } from './types';

export const inventoryErrorMessage: Record<InventoryErrorCode, string> = {
  game_not_found: 'Игра не найдена',
  unauthorized: 'Нужно войти снова',
  bag_full: 'Освободите ячейку в рюкзаке',
  invalid_equipment: 'Рюкзак изменился. Выберите инструмент заново',
  unknown: 'Не получилось загрузить инвентарь',
};
