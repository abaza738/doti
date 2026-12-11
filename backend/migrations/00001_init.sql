-- +goose Up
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

create table log_entries (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  date date not null,
  text text not null check (char_length(text) between 1 and 1000),
  tags text[] not null default '{}',
  search tsvector generated always as (to_tsvector('simple', text)) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index log_entries_user_id_idx on log_entries (user_id);
create index log_entries_user_date_idx on log_entries (user_id, date desc, created_at desc) where deleted_at is null;
create index log_entries_tags_idx on log_entries using gin (tags);
create index log_entries_search_idx on log_entries using gin (search);

create table log_entry_people (
  log_entry_id uuid not null references log_entries on delete cascade,
  person_id uuid not null references people on delete cascade,
  primary key (log_entry_id, person_id)
);
create index log_entry_people_person_idx on log_entry_people (person_id);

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

create table wins (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references users on delete cascade,
  text text not null,
  date date not null,
  impact text,
  goal_id uuid references goals on delete set null,
  log_entry_id uuid references log_entries on delete set null,
  tags text[] not null default '{}',
  search tsvector generated always as (to_tsvector('simple', text || ' ' || coalesce(impact, ''))) stored,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz
);
create index wins_user_id_idx on wins (user_id);
create index wins_user_date_idx on wins (user_id, date desc) where deleted_at is null;
create index wins_goal_idx on wins (goal_id);
create index wins_log_entry_idx on wins (log_entry_id);
create unique index wins_one_live_per_log_entry on wins (log_entry_id) where deleted_at is null;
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
create trigger log_entries_updated_at before update on log_entries for each row execute function set_updated_at();
create trigger commitments_updated_at before update on commitments for each row execute function set_updated_at();
create trigger goals_updated_at before update on goals for each row execute function set_updated_at();
create trigger goal_checkins_updated_at before update on goal_checkins for each row execute function set_updated_at();
create trigger wins_updated_at before update on wins for each row execute function set_updated_at();
create trigger weekly_reviews_updated_at before update on weekly_reviews for each row execute function set_updated_at();

-- +goose Down
drop table reminder_log, weekly_reviews, wins, goal_checkins, goals, commitments, log_entry_people, log_entries, people, auth_identities, sessions, users;
drop function set_updated_at;
