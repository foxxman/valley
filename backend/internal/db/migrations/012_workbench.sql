INSERT INTO items (slug, name, icon_key, description, max_stack) VALUES
    ('workbench', 'Верстак', 'workbench', 'Разместите верстак и нажмите E рядом с ним, чтобы открыть крафт.', 1)
ON CONFLICT (slug) DO NOTHING;
