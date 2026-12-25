ALTER TABLE workspaces RENAME TO projects;
ALTER TABLE sessions RENAME COLUMN workspace_id TO project_id;
ALTER TABLE session_runs RENAME COLUMN workspace_id TO project_id;

DROP INDEX idx_workspaces_client_id;
DROP INDEX idx_workspaces_client_name_nocase;
DROP INDEX idx_sessions_workspace_id;
CREATE INDEX idx_projects_client_id ON projects(client_id);
CREATE UNIQUE INDEX idx_projects_client_name_nocase
ON projects(COALESCE(client_id, ''), name COLLATE NOCASE);
CREATE INDEX idx_sessions_project_id ON sessions(project_id);

UPDATE aggregate_events
SET payload_json = json_remove(
    json_set(payload_json, '$.project_id', json_extract(payload_json, '$.workspace_id')),
    '$.workspace_id')
WHERE event_type IN ('session.created', 'session.moved')
  AND json_type(payload_json, '$.workspace_id') = 'text';

UPDATE aggregate_events
SET payload_json = json_remove(
    json_set(payload_json, '$.run.project_id', json_extract(payload_json, '$.run.workspace_id')),
    '$.run.workspace_id')
WHERE event_type LIKE 'session.run.%'
  AND json_type(payload_json, '$.run.workspace_id') = 'text';
