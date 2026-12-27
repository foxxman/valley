INSERT INTO items (slug, name, icon_key, description, max_stack) VALUES
('wood-bridge', 'Секция моста', 'wood-bridge', 'Настил для воды. До двух секций между берегами или столбами. На столб положите отдельную секцию. R меняет направление.', 50);

UPDATE items SET description='Поддерживает крышу в радиусе трёх клеток. В воде служит опорой моста. При разборе пролёты без опоры тонут.' WHERE slug='wood-post';
