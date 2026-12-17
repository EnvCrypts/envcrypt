-- +goose Up
CREATE INDEX idx_project_members_user ON project_members(user_id);

DROP INDEX idx_audit_logs_project_id;
DROP INDEX idx_audit_logs_timestamp;
CREATE INDEX idx_audit_logs_project_time ON audit_logs(project_id, timestamp DESC);

-- +goose Down
DROP INDEX idx_audit_logs_project_time;
CREATE INDEX idx_audit_logs_project_id ON audit_logs(project_id);
CREATE INDEX idx_audit_logs_timestamp ON audit_logs(timestamp DESC);

DROP INDEX idx_project_members_user;
