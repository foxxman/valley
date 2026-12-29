ALTER TABLE map_cells DROP CONSTRAINT map_cells_layer;
ALTER TABLE map_cells ADD CONSTRAINT map_cells_layer
    CHECK (layer IN ('terrain','tree','flora','feature','durability','floor','floor_durability','roof','rubble','torch','batch'));

UPDATE items SET description='Разместите до 6 снопов в суслон или загрузите до 20 на стойку.' WHERE slug='wheat-sheaf';
INSERT INTO items (slug,name,icon_key,description,max_stack) VALUES
 ('dry-sheaf','Сухой сноп','dry-sheaf','H — обмолотить вручную за 5 секунд. На току выход выше.',20),
 ('drying-rack','Сушильная стойка','drying-rack','Две клетки в ряд. Сушит до 20 снопов за 4 минуты.',1),
 ('threshing-floor','Ток','threshing-floor','Площадка 2×2 для обмолота. Нужен деревянный пол.',1),
 ('flail','Молотильный цеп','flail','Три удара по снопу на току дают 5 зерна и 2 соломы.',1),
 ('straw','Солома','straw','Из десяти единиц можно связать тюк.',50),
 ('straw-bale','Тюк соломы','straw-bale','Можно установить или разобрать на 10 единиц соломы.',5);
