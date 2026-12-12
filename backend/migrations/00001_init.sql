-- +goose Up
create extension if not exists btree_gist;

-- +goose StatementBegin
create function set_updated_at() returns trigger language plpgsql as $$
begin
  new.updated_at = now();
  return new;
end
$$;
-- +goose StatementEnd

create table users (
  id uuid primary key default gen_random_uuid(),
  email text not null unique,
  display_name text,
  avatar_url text,
  time_zone text not null default 'UTC',
  week_start int not null default 1 check (week_start between 0 and 6),
  review_day int not null default 5 check (review_day between 0 and 6),
  theme text not null default 'system' check (theme in ('system', 'light', 'dark')),
  review_reminder_enabled bool not null default false,
  review_reminder_time time not null default '15:00',
  digest_enabled bool not null default false,
  digest_time time not null default '09:00',
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);

create table sessions (
  id bytea primary key, -- sha256 of the cookie token
  user_id uuid not null references users on delete cascade,
  created_at timestamptz not null default now(),
  last_seen_at timestamptz not null default now(),
  expires_at timestamptz not null,
  user_agent text not null default '',
  ip text not null default ''
);
create index sessions_user_id_idx on sessions (user_id);
create index sessions_expires_at_idx on sessions (expires_at);

create table auth_identities (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  provider text not null check (provider in ('google', 'github')),
  provider_user_id text not null,
  email text not null,
  created_at timestamptz not null default now(),
  unique (provider, provider_user_id)
);
create index auth_identities_user_id_idx on auth_identities (user_id);

create table people (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  name text not null,
  role text,
  notes text,
  archived boolean not null default false,
  search tsvector generated always as (to_tsvector('simple', name || ' ' || coalesce(notes, ''))) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index people_user_id_idx on people (user_id);
create unique index people_user_name_uniq on people (user_id, lower(name)) where deleted_at is null;
create index people_search_idx on people using gin (search);

create table commitments (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  person_id uuid not null references people on delete cascade,
  direction text not null check (direction in ('i_owe', 'they_owe')),
  text text not null,
  due_date date,
  status text not null default 'open' check (status in ('open', 'done', 'dropped')),
  completed_at timestamptz,
  source text check (source in ('Slack', 'Email', '1:1', 'Meeting', 'Code review', 'Other')),
  notes text,
  search tsvector generated always as (to_tsvector('simple', text)) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index commitments_user_id_idx on commitments (user_id);
create index commitments_user_status_due_idx on commitments (user_id, status, due_date) where deleted_at is null;
create index commitments_person_idx on commitments (person_id);
create index commitments_search_idx on commitments using gin (search);

create table goals (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  title text not null,
  description text,
  status text not null default 'active' check (status in ('active', 'achieved', 'abandoned')),
  target_date date,
  sort_order int not null,
  search tsvector generated always as (to_tsvector('simple', title || ' ' || coalesce(description, ''))) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index goals_user_id_idx on goals (user_id);
create index goals_user_sort_idx on goals (user_id, sort_order) where deleted_at is null;
create index goals_search_idx on goals using gin (search);

create table goal_checkins (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  goal_id uuid not null references goals on delete cascade,
  month text not null check (month ~ '^\d{4}-(0[1-9]|1[0-2])$'),
  text text not null,
  search tsvector generated always as (to_tsvector('simple', text)) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index goal_checkins_user_id_idx on goal_checkins (user_id);
create unique index goal_checkins_goal_month_uniq on goal_checkins (goal_id, month) where deleted_at is null;
create index goal_checkins_search_idx on goal_checkins using gin (search);

-- Everything worth a line. An unfinished entry is a task: date is the day it is
-- planned for, and Now shows it. A done one is the log: date is the day it counts for.
-- "Paused" is not a status: it is an open entry with time on it.
create table entries (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  date date not null,
  text text not null check (char_length(text) between 1 and 1000),
  notes text check (char_length(notes) <= 5000),
  tags text[] not null default '{}',
  goal_id uuid references goals on delete set null,
  commitment_id uuid references commitments on delete set null,
  estimate_min int check (estimate_min between 1 and 1440),
  status text not null default 'done' check (status in ('open', 'active', 'parked', 'done', 'dropped')),
  park_until date,
  sort_order int not null default 0,
  completed_at timestamptz, -- when it was finished; null when it was written down as already done
  search tsvector generated always as (to_tsvector('simple', text || ' ' || coalesce(notes, ''))) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index entries_user_id_idx on entries (user_id);
create index entries_user_status_date_idx on entries (user_id, status, date desc) where deleted_at is null;
create index entries_goal_idx on entries (goal_id);
create index entries_commitment_idx on entries (commitment_id);
create index entries_tags_idx on entries using gin (tags);
create index entries_search_idx on entries using gin (search);
-- one running entry per user
create unique index entries_one_active on entries (user_id) where status = 'active' and deleted_at is null;

create table entry_people (
  entry_id uuid not null references entries on delete cascade,
  person_id uuid not null references people on delete cascade,
  primary key (entry_id, person_id)
);
create index entry_people_person_idx on entry_people (person_id);

-- One row per stretch of work. ended_at is null while it runs. The exclusion
-- constraint keeps a user's sessions from overlapping, which also means only
-- one can be open at a time (an open range runs to infinity).
create table work_sessions (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  entry_id uuid not null references entries on delete cascade,
  started_at timestamptz not null,
  ended_at timestamptz check (ended_at >= started_at),
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz,
  exclude using gist (user_id with =, tstzrange(started_at, ended_at, '[)') with &&) where (deleted_at is null)
);
create index work_sessions_entry_idx on work_sessions (entry_id);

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
-- Whole seconds, cut rather than rounded, so a running timer never steps back.
create function overlap_seconds(s timestamptz, e timestamptz, lo timestamptz, hi timestamptz) returns int
  language sql immutable return floor(greatest(0, extract(epoch from least(e, hi) - greatest(s, lo))))::int;

create table wins (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  text text not null,
  date date not null,
  impact text,
  goal_id uuid references goals on delete set null,
  entry_id uuid references entries on delete set null,
  tags text[] not null default '{}',
  search tsvector generated always as (to_tsvector('simple', text || ' ' || coalesce(impact, ''))) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index wins_user_id_idx on wins (user_id);
create index wins_user_date_idx on wins (user_id, date desc) where deleted_at is null;
create index wins_goal_idx on wins (goal_id);
create index wins_entry_idx on wins (entry_id);
create unique index wins_one_live_per_entry on wins (entry_id) where deleted_at is null;
create index wins_tags_idx on wins using gin (tags);
create index wins_search_idx on wins using gin (search);

create table weekly_reviews (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  week_start date not null,
  completed_at timestamptz,
  notes text,
  stats jsonb,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz,
  unique (user_id, week_start)
);

create table reminder_log (
  user_id uuid not null references users on delete cascade,
  kind text not null check (kind in ('review', 'digest')),
  for_date date not null,
  sent_at timestamptz not null default now(),
  primary key (user_id, kind, for_date)
);

create trigger users_updated_at before update on users for each row execute function set_updated_at();
create trigger people_updated_at before update on people for each row execute function set_updated_at();
create trigger entries_updated_at before update on entries for each row execute function set_updated_at();
create trigger work_sessions_updated_at before update on work_sessions for each row execute function set_updated_at();
create trigger clock_periods_updated_at before update on clock_periods for each row execute function set_updated_at();
create trigger commitments_updated_at before update on commitments for each row execute function set_updated_at();
create trigger goals_updated_at before update on goals for each row execute function set_updated_at();
create trigger goal_checkins_updated_at before update on goal_checkins for each row execute function set_updated_at();
create trigger wins_updated_at before update on wins for each row execute function set_updated_at();
create trigger weekly_reviews_updated_at before update on weekly_reviews for each row execute function set_updated_at();

-- +goose Down
drop table reminder_log, weekly_reviews, wins, clock_periods, work_sessions, entry_people, entries, goal_checkins, goals, commitments, people, auth_identities, sessions, users;
drop function overlap_seconds;
drop function set_updated_at;
