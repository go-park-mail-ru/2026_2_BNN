-- Приветственная заметка создаётся при регистрации, то есть из сервиса auth.
-- Функция выполняется с правами владельца, чтобы роли auth не нужен доступ к notes и blocks.
-- search_path фиксируется тот, с которым применяется миграция.
ALTER FUNCTION create_welcome_note() SECURITY DEFINER SET search_path FROM CURRENT;
