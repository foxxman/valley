INSERT INTO items (slug,name,icon_key,description,max_stack) VALUES
 ('wheat-grain','Зерно пшеницы','wheat-grain','Встаньте лицом к пашне и нажмите E для посева.',50),
 ('wheat-sheaf','Сноп пшеницы','wheat-sheaf','Собранный урожай. Можно хранить в сундуке.',20),
 ('wood-hoe','Деревянная мотыга','wood-hoe','E — вспахать землю за три удара или убрать стерню за два. X — удалить всходы.',1),
 ('stone-hoe','Каменная мотыга','stone-hoe','E — вспахать землю или убрать стерню за один удар. X — удалить всходы.',1),
 ('stone-sickle','Каменный серп','stone-sickle','E — сжать спелую пшеницу за один взмах.',1),
 ('stone-shovel','Каменная лопата','stone-shovel','E — вернуть пустую пашню в обычную землю.',1);

ALTER TABLE map_cells ADD COLUMN farmer_id uuid REFERENCES players(id) ON DELETE SET NULL,
 ADD COLUMN field_hits smallint NOT NULL DEFAULT 0;
