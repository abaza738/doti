-- +goose Up
-- Whole seconds, cut rather than rounded, so a running timer never steps back.
create or replace function overlap_seconds(s timestamptz, e timestamptz, lo timestamptz, hi timestamptz) returns int
  language sql immutable return floor(greatest(0, extract(epoch from least(e, hi) - greatest(s, lo))))::int;

-- Sessions now go with their task, so a deleted task no longer holds on to its time.
update task_sessions s set deleted_at = t.deleted_at from tasks t
where t.id = s.task_id and t.deleted_at is not null and s.deleted_at is null;

-- +goose Down
create or replace function overlap_seconds(s timestamptz, e timestamptz, lo timestamptz, hi timestamptz) returns int
  language sql immutable return greatest(0, extract(epoch from least(e, hi) - greatest(s, lo)))::int;
