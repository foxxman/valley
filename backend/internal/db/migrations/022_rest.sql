CREATE TABLE player_vitals (
    game_id UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    state JSONB NOT NULL,
    PRIMARY KEY (game_id, player_id)
);

INSERT INTO items (slug, name, icon_key, description, max_stack) VALUES
('straw-mat', 'Соломенная подстилка', 'straw-mat', 'Сон до 15 усталости. E рядом для отдыха.', 1),
('sleeping-bag', 'Спальный мешок', 'sleeping-bag', 'Сон до 10 усталости. E рядом для отдыха.', 1),
('campfire', 'Костёр', 'campfire', 'Свет и отдых до 40 усталости. E рядом для отдыха.', 1),
('chair', 'Стул', 'chair', 'Отдых до 55 усталости. E рядом для отдыха.', 1),
('bed', 'Кровать', 'bed', 'Сон до 0 усталости. E рядом для отдыха.', 1),
('soft-bed', 'Мягкая кровать', 'soft-bed', 'Сон на 25% быстрее. E рядом для отдыха.', 1),
('royal-bed', 'Резная кровать', 'royal-bed', 'Сон на 50% быстрее. E рядом для отдыха.', 1),
('window', 'Стена с окном', 'window', 'Заменяет секцию стены. +5 комфорта.', 1),
('stove', 'Печь', 'stove', 'Свет и тепло. +10 комфорта за тепло.', 1),
('table', 'Стол', 'table', '+5 комфорта.', 1),
('wardrobe', 'Шкаф', 'wardrobe', '+5 комфорта.', 1),
('rug', 'Ковёр', 'rug', 'Напольное покрытие. +5 комфорта.', 1),
('nightstand', 'Тумбочка', 'nightstand', '+5 комфорта.', 1),
('planter', 'Цветы в горшке', 'planter', '+5 комфорта.', 1),
('painting', 'Картина на подставке', 'painting', '+5 комфорта.', 1);
