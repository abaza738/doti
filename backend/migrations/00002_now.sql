-- +goose Up
create extension if not exists btree_gist;

create table tasks (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  title text not null check (char_length(title) between 1 and 200),
  notes text check (char_length(notes) <= 5000),
  tags text[] not null default '{}',
  goal_id uuid references goals on delete set null,
  commitment_id uuid references commitments on delete set null,
  log_entry_id uuid references log_entries on delete set null,
  estimate_min int check (estimate_min between 1 and 1440),
  status text not null default 'open' check (status in ('open', 'active', 'parked', 'done', 'dropped')),
  planned_for date not null,
  park_until date,
  sort_order int not null,
  completed_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index tasks_user_status_idx on tasks (user_id, status, planned_for) where deleted_at is null;
-- a log entry comes from at most one task
create unique index tasks_log_entry_uniq on tasks (log_entry_id) where log_entry_id is not null and deleted_at is null;
-- one running task per user
create unique index tasks_one_active on tasks (user_id) where status = 'active' and deleted_at is null;

-- One row per stretch of work. ended_at is null while it runs. The exclusion
-- constraint keeps a user's sessions from overlapping, which also means only
-- one can be open at a time (an open range runs to infinity).
create table task_sessions (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  task_id uuid not null references tasks on delete cascade,
  started_at timestamptz not null,
  ended_at timestamptz check (ended_at >= started_at),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz,
  exclude using gist (user_id with =, tstzrange(started_at, ended_at, '[)') with &&) where (deleted_at is null)
);
create index task_sessions_task_idx on task_sessions (task_id);

-- Clock in/out: the parts of the day the user was at work.
create table clock_periods (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  started_at timestamptz not null,
  ended_at timestamptz check (ended_at >= started_at),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  exclude using gist (user_id with =, tstzrange(started_at, ended_at, '[)') with &&)
);

-- Seconds of [s, e) that fall inside [lo, hi). Splits sessions at day bounds.
create function overlap_seconds(s timestamptz, e timestamptz, lo timestamptz, hi timestamptz) returns int
  language sql immutable return greatest(0, extract(epoch from least(e, hi) - greatest(s, lo)))::int;

create trigger tasks_updated_at before update on tasks for each row execute function set_updated_at();
create trigger task_sessions_updated_at before update on task_sessions for each row execute function set_updated_at();
create trigger clock_periods_updated_at before update on clock_periods for each row execute function set_updated_at();

-- +goose Down
drop table clock_periods, task_sessions, tasks;
drop function overlap_seconds;
