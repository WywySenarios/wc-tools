--liquibase formatted sql

--changeset wc_tools_migrator:tool-input-1
-- Tool input observability, owned by wc-tools.
-- The inverted FK points at the core event_tool_call(event_id, name).

CREATE SCHEMA IF NOT EXISTS wc_tools;

CREATE TABLE tool_input (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    call_event_id  BIGINT NOT NULL,
    tool           TEXT NOT NULL,
    schema_version INTEGER NOT NULL CHECK (schema_version >= 1),
    recorded_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tool_input_call_fk FOREIGN KEY (call_event_id, tool)
        REFERENCES event_tool_call (event_id, name) ON DELETE CASCADE,
    CONSTRAINT tool_input_one_per_call UNIQUE (call_event_id),
    CONSTRAINT tool_input_id_tool_unique UNIQUE (id, tool)
);

CREATE TABLE tool_input_bash (
    tool_input_id BIGINT PRIMARY KEY,
    tool          TEXT NOT NULL DEFAULT 'bash' CHECK (tool = 'bash'),
    command       TEXT NOT NULL CHECK (command <> ''),
    timeout_s     NUMERIC NOT NULL CHECK (timeout_s >= 1),
    workdir       TEXT NOT NULL,
    CONSTRAINT tool_input_bash_parent_fk FOREIGN KEY (tool_input_id, tool)
        REFERENCES tool_input (id, tool) ON DELETE CASCADE
);

--changeset wc_tools_migrator:tool-input-migrate-1 splitStatements:false
CREATE OR REPLACE FUNCTION wc_tools.record_input(
    call_event_id BIGINT,
    tool TEXT,
    payload JSONB
) RETURNS BIGINT
LANGUAGE plpgsql
SECURITY INVOKER
SET search_path = public
AS $$
DECLARE
    input_id BIGINT;
BEGIN
    INSERT INTO tool_input (call_event_id, tool, schema_version)
    VALUES (
        call_event_id,
        tool,
        COALESCE((payload->>'schema_version')::integer, 1)
    )
    RETURNING id INTO input_id;

    CASE tool
        WHEN 'bash' THEN
            INSERT INTO tool_input_bash
                (tool_input_id, tool, command, timeout_s, workdir)
            VALUES (
                input_id,
                tool,
                payload->>'command',
                COALESCE((payload->>'timeout_s')::numeric,
                         (payload->>'timeout')::numeric,
                         60),
                COALESCE(payload->>'workdir', '')
            );
        ELSE
            RAISE EXCEPTION 'no tool_input detail table for %', tool;
    END CASE;

    RETURN input_id;
END;
$$;

--changeset wc_tools_migrator:grants-tools-1
GRANT SELECT, INSERT, UPDATE, DELETE ON tool_input, tool_input_bash TO wc_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO wc_app;
GRANT USAGE ON SCHEMA wc_tools TO wc_app;
REVOKE ALL ON FUNCTION wc_tools.record_input(BIGINT, TEXT, JSONB) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION wc_tools.record_input(BIGINT, TEXT, JSONB) TO wc_app;
--rollback REVOKE EXECUTE ON FUNCTION wc_tools.record_input(BIGINT, TEXT, JSONB) FROM wc_app;
--rollback REVOKE USAGE ON SCHEMA wc_tools FROM wc_app;
--rollback REVOKE SELECT, INSERT, UPDATE, DELETE ON tool_input, tool_input_bash FROM wc_app;

--changeset wc_tools_migrator:tool-input-write-1
CREATE TABLE tool_input_write (
    tool_input_id BIGINT PRIMARY KEY,
    tool          TEXT NOT NULL DEFAULT 'write' CHECK (tool = 'write'),
    file          TEXT NOT NULL CHECK (file <> ''),
    content       TEXT NOT NULL,
    CONSTRAINT tool_input_write_parent_fk FOREIGN KEY (tool_input_id, tool)
        REFERENCES tool_input (id, tool) ON DELETE CASCADE
);

--changeset wc_tools_migrator:tool-input-edit-1
CREATE TABLE tool_input_edit (
    tool_input_id BIGINT PRIMARY KEY,
    tool          TEXT NOT NULL DEFAULT 'edit' CHECK (tool = 'edit'),
    file          TEXT NOT NULL CHECK (file <> ''),
    old_string    TEXT NOT NULL,
    new_string    TEXT NOT NULL,
    replace_all   BOOLEAN NOT NULL,
    CONSTRAINT tool_input_edit_parent_fk FOREIGN KEY (tool_input_id, tool)
        REFERENCES tool_input (id, tool) ON DELETE CASCADE
);

--changeset wc_tools_migrator:tool-input-migrate-2 splitStatements:false
CREATE OR REPLACE FUNCTION wc_tools.record_input(
    call_event_id BIGINT,
    tool TEXT,
    payload JSONB
) RETURNS BIGINT
LANGUAGE plpgsql
SECURITY INVOKER
SET search_path = public
AS $$
DECLARE
    input_id BIGINT;
BEGIN
    INSERT INTO tool_input (call_event_id, tool, schema_version)
    VALUES (
        call_event_id,
        tool,
        COALESCE((payload->>'schema_version')::integer, 1)
    )
    RETURNING id INTO input_id;

    CASE tool
        WHEN 'bash' THEN
            INSERT INTO tool_input_bash
                (tool_input_id, tool, command, timeout_s, workdir)
            VALUES (
                input_id,
                tool,
                payload->>'command',
                COALESCE((payload->>'timeout_s')::numeric,
                         (payload->>'timeout')::numeric,
                         60),
                COALESCE(payload->>'workdir', '')
            );
        WHEN 'write' THEN
            INSERT INTO tool_input_write
                (tool_input_id, tool, file, content)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'content'
            );
        WHEN 'edit' THEN
            INSERT INTO tool_input_edit
                (tool_input_id, tool, file, old_string, new_string, replace_all)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'oldString',
                payload->>'newString',
                COALESCE((payload->>'replaceAll')::boolean, false)
            );
        ELSE
            RAISE EXCEPTION 'no tool_input detail table for %', tool;
    END CASE;

    RETURN input_id;
END;
$$;

--changeset wc_tools_migrator:grants-tools-2
GRANT SELECT, INSERT, UPDATE, DELETE ON tool_input_write, tool_input_edit TO wc_app;
--rollback REVOKE SELECT, INSERT, UPDATE, DELETE ON tool_input_write, tool_input_edit FROM wc_app;

--changeset wc_tools_migrator:tool-input-read-1
CREATE TABLE tool_input_read (
    tool_input_id BIGINT PRIMARY KEY,
    tool          TEXT NOT NULL DEFAULT 'read' CHECK (tool = 'read'),
    file          TEXT NOT NULL CHECK (file <> ''),
    line_offset   INTEGER NOT NULL CHECK (line_offset >= 1),
    max_lines     INTEGER CHECK (max_lines >= 1),
    max_bytes     INTEGER CHECK (max_bytes >= 1),
    CONSTRAINT tool_input_read_parent_fk FOREIGN KEY (tool_input_id, tool)
        REFERENCES tool_input (id, tool) ON DELETE CASCADE
);

--changeset wc_tools_migrator:tool-input-migrate-3 splitStatements:false
CREATE OR REPLACE FUNCTION wc_tools.record_input(
    call_event_id BIGINT,
    tool TEXT,
    payload JSONB
) RETURNS BIGINT
LANGUAGE plpgsql
SECURITY INVOKER
SET search_path = public
AS $$
DECLARE
    input_id BIGINT;
BEGIN
    INSERT INTO tool_input (call_event_id, tool, schema_version)
    VALUES (
        call_event_id,
        tool,
        COALESCE((payload->>'schema_version')::integer, 1)
    )
    RETURNING id INTO input_id;

    CASE tool
        WHEN 'bash' THEN
            INSERT INTO tool_input_bash
                (tool_input_id, tool, command, timeout_s, workdir)
            VALUES (
                input_id,
                tool,
                payload->>'command',
                COALESCE((payload->>'timeout_s')::numeric,
                         (payload->>'timeout')::numeric,
                         60),
                COALESCE(payload->>'workdir', '')
            );
        WHEN 'write' THEN
            INSERT INTO tool_input_write
                (tool_input_id, tool, file, content)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'content'
            );
        WHEN 'edit' THEN
            INSERT INTO tool_input_edit
                (tool_input_id, tool, file, old_string, new_string, replace_all)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'oldString',
                payload->>'newString',
                COALESCE((payload->>'replaceAll')::boolean, false)
            );
        WHEN 'read' THEN
            INSERT INTO tool_input_read
                (tool_input_id, tool, file, line_offset, max_lines, max_bytes)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                COALESCE((payload->>'offset')::integer, 1),
                (payload->>'max_lines')::integer,
                (payload->>'max_bytes')::integer
            );
        ELSE
            RAISE EXCEPTION 'no tool_input detail table for %', tool;
    END CASE;

    RETURN input_id;
END;
$$;

--changeset wc_tools_migrator:grants-tools-3
GRANT SELECT, INSERT, UPDATE, DELETE ON tool_input_read TO wc_app;
--rollback REVOKE SELECT, INSERT, UPDATE, DELETE ON tool_input_read FROM wc_app;

--changeset wc_tools_migrator:tool-input-grep-1
CREATE TABLE tool_input_grep (
    tool_input_id BIGINT PRIMARY KEY,
    tool          TEXT NOT NULL DEFAULT 'grep' CHECK (tool = 'grep'),
    pattern       TEXT NOT NULL CHECK (pattern <> ''),
    path          TEXT NOT NULL CHECK (path <> ''),
    glob          TEXT,
    max_results   INTEGER NOT NULL CHECK (max_results BETWEEN 1 AND 1000),
    CONSTRAINT tool_input_grep_parent_fk FOREIGN KEY (tool_input_id, tool)
        REFERENCES tool_input (id, tool) ON DELETE CASCADE
);

--changeset wc_tools_migrator:tool-input-migrate-4 splitStatements:false
CREATE OR REPLACE FUNCTION wc_tools.record_input(
    call_event_id BIGINT,
    tool TEXT,
    payload JSONB
) RETURNS BIGINT
LANGUAGE plpgsql
SECURITY INVOKER
SET search_path = public
AS $$
DECLARE
    input_id BIGINT;
BEGIN
    INSERT INTO tool_input (call_event_id, tool, schema_version)
    VALUES (
        call_event_id,
        tool,
        COALESCE((payload->>'schema_version')::integer, 1)
    )
    RETURNING id INTO input_id;

    CASE tool
        WHEN 'bash' THEN
            INSERT INTO tool_input_bash
                (tool_input_id, tool, command, timeout_s, workdir)
            VALUES (
                input_id,
                tool,
                payload->>'command',
                COALESCE((payload->>'timeout_s')::numeric,
                         (payload->>'timeout')::numeric,
                         60),
                COALESCE(payload->>'workdir', '')
            );
        WHEN 'write' THEN
            INSERT INTO tool_input_write
                (tool_input_id, tool, file, content)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'content'
            );
        WHEN 'edit' THEN
            INSERT INTO tool_input_edit
                (tool_input_id, tool, file, old_string, new_string, replace_all)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'oldString',
                payload->>'newString',
                COALESCE((payload->>'replaceAll')::boolean, false)
            );
        WHEN 'read' THEN
            INSERT INTO tool_input_read
                (tool_input_id, tool, file, line_offset, max_lines, max_bytes)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                COALESCE((payload->>'offset')::integer, 1),
                (payload->>'max_lines')::integer,
                (payload->>'max_bytes')::integer
            );
        WHEN 'grep' THEN
            INSERT INTO tool_input_grep
                (tool_input_id, tool, pattern, path, glob, max_results)
            VALUES (
                input_id,
                tool,
                payload->>'pattern',
                COALESCE(NULLIF(payload->>'path', ''), '.'),
                payload->>'glob',
                COALESCE((payload->>'max_results')::integer, 100)
            );
        ELSE
            RAISE EXCEPTION 'no tool_input detail table for %', tool;
    END CASE;

    RETURN input_id;
END;
$$;

--changeset wc_tools_migrator:grants-tools-4
GRANT SELECT, INSERT, UPDATE, DELETE ON tool_input_grep TO wc_app;
--rollback REVOKE SELECT, INSERT, UPDATE, DELETE ON tool_input_grep FROM wc_app;

--changeset wc_tools_migrator:tool-input-glob-1
CREATE TABLE tool_input_glob (
    tool_input_id BIGINT PRIMARY KEY,
    tool          TEXT NOT NULL DEFAULT 'glob' CHECK (tool = 'glob'),
    pattern       TEXT NOT NULL CHECK (pattern <> ''),
    path          TEXT NOT NULL CHECK (path <> ''),
    max_results   INTEGER NOT NULL CHECK (max_results BETWEEN 1 AND 1000),
    CONSTRAINT tool_input_glob_parent_fk FOREIGN KEY (tool_input_id, tool)
        REFERENCES tool_input (id, tool) ON DELETE CASCADE
);

--changeset wc_tools_migrator:tool-input-migrate-5 splitStatements:false
CREATE OR REPLACE FUNCTION wc_tools.record_input(
    call_event_id BIGINT,
    tool TEXT,
    payload JSONB
) RETURNS BIGINT
LANGUAGE plpgsql
SECURITY INVOKER
SET search_path = public
AS $$
DECLARE
    input_id BIGINT;
BEGIN
    INSERT INTO tool_input (call_event_id, tool, schema_version)
    VALUES (
        call_event_id,
        tool,
        COALESCE((payload->>'schema_version')::integer, 1)
    )
    RETURNING id INTO input_id;

    CASE tool
        WHEN 'bash' THEN
            INSERT INTO tool_input_bash
                (tool_input_id, tool, command, timeout_s, workdir)
            VALUES (
                input_id,
                tool,
                payload->>'command',
                COALESCE((payload->>'timeout_s')::numeric,
                         (payload->>'timeout')::numeric,
                         60),
                COALESCE(payload->>'workdir', '')
            );
        WHEN 'write' THEN
            INSERT INTO tool_input_write
                (tool_input_id, tool, file, content)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'content'
            );
        WHEN 'edit' THEN
            INSERT INTO tool_input_edit
                (tool_input_id, tool, file, old_string, new_string, replace_all)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                payload->>'oldString',
                payload->>'newString',
                COALESCE((payload->>'replaceAll')::boolean, false)
            );
        WHEN 'read' THEN
            INSERT INTO tool_input_read
                (tool_input_id, tool, file, line_offset, max_lines, max_bytes)
            VALUES (
                input_id,
                tool,
                payload->>'file',
                COALESCE((payload->>'offset')::integer, 1),
                (payload->>'max_lines')::integer,
                (payload->>'max_bytes')::integer
            );
        WHEN 'grep' THEN
            INSERT INTO tool_input_grep
                (tool_input_id, tool, pattern, path, glob, max_results)
            VALUES (
                input_id,
                tool,
                payload->>'pattern',
                COALESCE(NULLIF(payload->>'path', ''), '.'),
                payload->>'glob',
                COALESCE((payload->>'max_results')::integer, 100)
            );
        WHEN 'glob' THEN
            INSERT INTO tool_input_glob
                (tool_input_id, tool, pattern, path, max_results)
            VALUES (
                input_id,
                tool,
                payload->>'pattern',
                COALESCE(NULLIF(payload->>'path', ''), '.'),
                COALESCE((payload->>'max_results')::integer, 100)
            );
        ELSE
            RAISE EXCEPTION 'no tool_input detail table for %', tool;
    END CASE;

    RETURN input_id;
END;
$$;

--changeset wc_tools_migrator:grants-tools-5
GRANT SELECT, INSERT, UPDATE, DELETE ON tool_input_glob TO wc_app;
--rollback REVOKE SELECT, INSERT, UPDATE, DELETE ON tool_input_glob FROM wc_app;
