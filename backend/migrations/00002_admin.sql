-- +goose Up
-- For the admin page: how many requests failed per day (UTC), nothing about them.
create table error_counts (
  day date primary key,
  count int not null default 0
);

-- One row per finished backup, written by deploy/backup.sh.
create table backup_runs (
  finished_at timestamptz not null default now()
);

-- +goose Down
drop table backup_runs, error_counts;
