--
-- PostgreSQL database dump
--


-- Dumped from database version 17.12
-- Dumped by pg_dump version 17.12

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: pg_stat_statements; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pg_stat_statements WITH SCHEMA public;


--
-- Name: EXTENSION pg_stat_statements; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION pg_stat_statements IS 'track planning and execution statistics of all SQL statements executed';


--
-- Name: bnn_collaborator_notify(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.bnn_collaborator_notify() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM pg_notify('bnn_note_changes', OLD.note_id::text);
    ELSE
        PERFORM pg_notify('bnn_note_changes', NEW.note_id::text);
    END IF;
    RETURN NULL;
END;
$$;


--
-- Name: bnn_note_notify(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.bnn_note_notify() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM pg_notify('bnn_note_changes', OLD.id::text);
    ELSE
        PERFORM pg_notify('bnn_note_changes', NEW.id::text);
    END IF;
    RETURN NULL;
END;
$$;


--
-- Name: bnn_note_revision(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.bnn_note_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.version := OLD.version + 1;
    NEW.updated_at := greatest(clock_timestamp(), OLD.updated_at + interval '1 microsecond');
    RETURN NEW;
END;
$$;


--
-- Name: bnn_touch_related_notes(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.bnn_touch_related_notes() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    previous_row jsonb;
    next_row jsonb;
    affected uuid[];
    target uuid;
BEGIN
    IF TG_OP <> 'INSERT' THEN previous_row := to_jsonb(OLD); END IF;
    IF TG_OP <> 'DELETE' THEN next_row := to_jsonb(NEW); END IF;
    IF TG_OP = 'UPDATE' AND
       (previous_row - 'updated_at') IS NOT DISTINCT FROM (next_row - 'updated_at') THEN
        RETURN NULL;
    END IF;

    IF TG_TABLE_NAME IN ('blocks', 'note_tags', 'note_collaborators') THEN
        affected := ARRAY[(previous_row->>'note_id')::uuid, (next_row->>'note_id')::uuid];
    ELSIF TG_TABLE_NAME = 'attachments' THEN
        SELECT array_agg(DISTINCT note_id) INTO affected FROM blocks
        WHERE id IN ((previous_row->>'block_id')::uuid, (next_row->>'block_id')::uuid);
    ELSIF TG_TABLE_NAME = 'tags' THEN
        SELECT array_agg(DISTINCT note_id) INTO affected FROM note_tags
        WHERE tag_id IN ((previous_row->>'id')::uuid, (next_row->>'id')::uuid);
    ELSIF TG_TABLE_NAME = 'notes' THEN
        IF TG_OP = 'UPDATE' AND
           previous_row->>'parent_note_id' IS NOT DISTINCT FROM next_row->>'parent_note_id' THEN
            RETURN NULL;
        END IF;
        affected := ARRAY[(previous_row->>'parent_note_id')::uuid, (next_row->>'parent_note_id')::uuid];
    END IF;

    FOR target IN SELECT id FROM notes WHERE id = ANY(affected) ORDER BY id FOR UPDATE LOOP
        UPDATE notes SET updated_at = clock_timestamp() WHERE id = target;
    END LOOP;
    RETURN NULL;
END;
$$;


--
-- Name: create_welcome_note(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.create_welcome_note() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO '$user', 'public'
    AS $$
DECLARE
    welcome_note_id UUID := gen_random_uuid();
    welcome_block_id UUID;
    block_content JSONB;
BEGIN
    INSERT INTO notes (id, created_by, title, icon)
    VALUES (welcome_note_id, NEW.id, 'Добро пожаловать', '👋');

    FOR block_content IN SELECT value FROM jsonb_array_elements(jsonb_build_array(
        jsonb_build_object('type', 'heading', 'text', format('Привет, %s!', NEW.login)),
        jsonb_build_object('type', 'text', 'text', 'Это Brand New Notes — место для твоих заметок и идей. Вот что здесь можно делать:'),
        jsonb_build_object('type', 'bulleted', 'text', 'Создавать заметки и вкладывать их друг в друга'),
        jsonb_build_object('type', 'bulleted', 'text', 'Добавлять заголовки, списки, чек-листы и цитаты'),
        jsonb_build_object('type', 'bulleted', 'text', 'Прикреплять файлы и картинки прямо в текст'),
        jsonb_build_object('type', 'bulleted', 'text', 'Отмечать заметки тегами и добавлять в избранное'),
        jsonb_build_object('type', 'bulleted', 'text', 'Ставить аватарку и включать двухфакторную защиту в профиле'),
        jsonb_build_object('type', 'checklist', 'text', 'Прочитать эту заметку', 'checked', true),
        jsonb_build_object('type', 'checklist', 'text', 'Создать свою первую заметку', 'checked', false)
    ))
    LOOP
        welcome_block_id := gen_random_uuid();

        INSERT INTO blocks (id, note_id, content)
        VALUES (welcome_block_id, welcome_note_id, block_content);

        UPDATE notes SET block_ids = array_append(block_ids, welcome_block_id)
        WHERE id = welcome_note_id;
    END LOOP;

    RETURN NEW;
END;
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: api_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.api_tokens (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    name text NOT NULL,
    token_hash bytea NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_used_at timestamp with time zone
);


--
-- Name: attachments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.attachments (
    id uuid NOT NULL,
    block_id uuid NOT NULL,
    path text NOT NULL
);


--
-- Name: blocks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.blocks (
    id uuid NOT NULL,
    note_id uuid NOT NULL,
    content jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: favorite; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.favorite (
    user_id uuid NOT NULL,
    note_id uuid NOT NULL
);


--
-- Name: note_collaborators; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.note_collaborators (
    note_id uuid NOT NULL,
    user_id uuid NOT NULL,
    role character varying(20) DEFAULT 'viewer'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT valid_role CHECK (((role)::text = ANY ((ARRAY['editor'::character varying, 'viewer'::character varying])::text[])))
);


--
-- Name: note_tags; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.note_tags (
    note_id uuid NOT NULL,
    tag_id uuid NOT NULL
);


--
-- Name: notes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notes (
    id uuid NOT NULL,
    parent_note_id uuid,
    created_by uuid NOT NULL,
    title character varying(255) DEFAULT ''::character varying NOT NULL,
    header text DEFAULT ''::text NOT NULL,
    icon text DEFAULT ''::text NOT NULL,
    block_ids uuid[] DEFAULT '{}'::uuid[] NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    CONSTRAINT notes_version_check CHECK ((version > 0))
);


--
-- Name: refresh_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.refresh_tokens (
    token_hash bytea NOT NULL,
    user_id uuid NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    revoked_at timestamp with time zone
);


--
-- Name: tags; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tags (
    id uuid NOT NULL,
    created_by uuid NOT NULL,
    name text NOT NULL,
    color text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tags_color_hex CHECK ((color ~ '^#[0-9a-fA-F]{8}$'::text)),
    CONSTRAINT tags_name_length CHECK (((char_length(name) >= 1) AND (char_length(name) <= 30)))
);


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id uuid NOT NULL,
    login text NOT NULL,
    password_hash bytea,
    avatar text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    totp_secret character varying(255),
    is_2fa_enabled boolean DEFAULT false NOT NULL,
    email text,
    is_external boolean DEFAULT false NOT NULL,
    CONSTRAINT users_login_length CHECK (((char_length(login) >= 3) AND (char_length(login) <= 255)))
);


--
-- Name: api_tokens api_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT api_tokens_pkey PRIMARY KEY (id);


--
-- Name: api_tokens api_tokens_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT api_tokens_token_hash_key UNIQUE (token_hash);


--
-- Name: attachments attachments_path_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.attachments
    ADD CONSTRAINT attachments_path_key UNIQUE (path);


--
-- Name: attachments attachments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.attachments
    ADD CONSTRAINT attachments_pkey PRIMARY KEY (id);


--
-- Name: blocks blocks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blocks
    ADD CONSTRAINT blocks_pkey PRIMARY KEY (id);


--
-- Name: favorite favorite_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.favorite
    ADD CONSTRAINT favorite_pkey PRIMARY KEY (user_id, note_id);


--
-- Name: note_collaborators note_collaborators_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.note_collaborators
    ADD CONSTRAINT note_collaborators_pkey PRIMARY KEY (note_id, user_id);


--
-- Name: note_tags note_tags_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.note_tags
    ADD CONSTRAINT note_tags_pkey PRIMARY KEY (note_id, tag_id);


--
-- Name: notes notes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notes
    ADD CONSTRAINT notes_pkey PRIMARY KEY (id);


--
-- Name: refresh_tokens refresh_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_pkey PRIMARY KEY (token_hash);


--
-- Name: tags tags_created_by_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_created_by_name_key UNIQUE (created_by, name);


--
-- Name: tags tags_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_pkey PRIMARY KEY (id);


--
-- Name: users users_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);


--
-- Name: users users_login_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_login_key UNIQUE (login);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: api_tokens_user_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX api_tokens_user_id_idx ON public.api_tokens USING btree (user_id);


--
-- Name: attachments_block_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX attachments_block_id_idx ON public.attachments USING btree (block_id);


--
-- Name: blocks_note_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX blocks_note_id_idx ON public.blocks USING btree (note_id);


--
-- Name: favorite_note_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX favorite_note_id_idx ON public.favorite USING btree (note_id);


--
-- Name: note_collaborators_user_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX note_collaborators_user_id_idx ON public.note_collaborators USING btree (user_id);


--
-- Name: note_tags_tag_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX note_tags_tag_id_idx ON public.note_tags USING btree (tag_id);


--
-- Name: notes_created_by_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX notes_created_by_idx ON public.notes USING btree (created_by);


--
-- Name: notes_parent_note_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX notes_parent_note_id_idx ON public.notes USING btree (parent_note_id);


--
-- Name: refresh_tokens_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX refresh_tokens_id_idx ON public.refresh_tokens USING btree (id);


--
-- Name: refresh_tokens_user_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX refresh_tokens_user_id_idx ON public.refresh_tokens USING btree (user_id);


--
-- Name: attachments bnn_attachment_change; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_attachment_change AFTER INSERT OR DELETE OR UPDATE ON public.attachments FOR EACH ROW EXECUTE FUNCTION public.bnn_touch_related_notes();


--
-- Name: blocks bnn_block_change; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_block_change AFTER INSERT OR DELETE OR UPDATE ON public.blocks FOR EACH ROW EXECUTE FUNCTION public.bnn_touch_related_notes();


--
-- Name: note_collaborators bnn_collaborator_change; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_collaborator_change AFTER INSERT OR DELETE OR UPDATE ON public.note_collaborators FOR EACH ROW EXECUTE FUNCTION public.bnn_collaborator_notify();


--
-- Name: notes bnn_note_notify; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_note_notify AFTER INSERT OR DELETE OR UPDATE ON public.notes FOR EACH ROW EXECUTE FUNCTION public.bnn_note_notify();


--
-- Name: notes bnn_note_parent; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_note_parent AFTER INSERT OR DELETE OR UPDATE ON public.notes FOR EACH ROW EXECUTE FUNCTION public.bnn_touch_related_notes();


--
-- Name: notes bnn_note_revision; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_note_revision BEFORE UPDATE ON public.notes FOR EACH ROW EXECUTE FUNCTION public.bnn_note_revision();


--
-- Name: note_tags bnn_note_tag_change; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_note_tag_change AFTER INSERT OR DELETE OR UPDATE ON public.note_tags FOR EACH ROW EXECUTE FUNCTION public.bnn_touch_related_notes();


--
-- Name: tags bnn_tag_change; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_tag_change AFTER UPDATE ON public.tags FOR EACH ROW EXECUTE FUNCTION public.bnn_touch_related_notes();


--
-- Name: tags bnn_tag_delete; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER bnn_tag_delete BEFORE DELETE ON public.tags FOR EACH ROW EXECUTE FUNCTION public.bnn_touch_related_notes();


--
-- Name: users users_welcome_note; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER users_welcome_note AFTER INSERT ON public.users FOR EACH ROW EXECUTE FUNCTION public.create_welcome_note();


--
-- Name: api_tokens api_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT api_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: attachments attachments_block_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.attachments
    ADD CONSTRAINT attachments_block_id_fkey FOREIGN KEY (block_id) REFERENCES public.blocks(id) ON DELETE CASCADE;


--
-- Name: blocks blocks_note_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blocks
    ADD CONSTRAINT blocks_note_id_fkey FOREIGN KEY (note_id) REFERENCES public.notes(id) ON DELETE CASCADE;


--
-- Name: favorite favorite_note_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.favorite
    ADD CONSTRAINT favorite_note_id_fkey FOREIGN KEY (note_id) REFERENCES public.notes(id) ON DELETE CASCADE;


--
-- Name: favorite favorite_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.favorite
    ADD CONSTRAINT favorite_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: note_collaborators note_collaborators_note_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.note_collaborators
    ADD CONSTRAINT note_collaborators_note_id_fkey FOREIGN KEY (note_id) REFERENCES public.notes(id) ON DELETE CASCADE;


--
-- Name: note_collaborators note_collaborators_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.note_collaborators
    ADD CONSTRAINT note_collaborators_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: note_tags note_tags_note_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.note_tags
    ADD CONSTRAINT note_tags_note_id_fkey FOREIGN KEY (note_id) REFERENCES public.notes(id) ON DELETE CASCADE;


--
-- Name: note_tags note_tags_tag_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.note_tags
    ADD CONSTRAINT note_tags_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES public.tags(id) ON DELETE CASCADE;


--
-- Name: notes notes_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notes
    ADD CONSTRAINT notes_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: notes notes_parent_note_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notes
    ADD CONSTRAINT notes_parent_note_id_fkey FOREIGN KEY (parent_note_id) REFERENCES public.notes(id) ON DELETE CASCADE;


--
-- Name: refresh_tokens refresh_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: tags tags_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--


