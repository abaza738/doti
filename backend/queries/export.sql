-- name: ExportPeople :many
select id, user_id, name, role, notes, archived, created_at, updated_at, deleted_at from people where user_id = $1 and deleted_at is null order by created_at;

-- name: ExportEntries :many
select id, user_id, date, text, notes, tags, goal_id, commitment_id, estimate_min, status, park_until, sort_order, completed_at, created_at
from entries where user_id = $1 and deleted_at is null order by date, sort_order, created_at;

-- name: ExportEntryPeople :many
select ep.entry_id, ep.person_id from entry_people ep
join entries e on e.id = ep.entry_id and e.deleted_at is null
join people p on p.id = ep.person_id and p.deleted_at is null
where e.user_id = $1;

-- name: ExportCommitments :many
select id, user_id, person_id, direction, text, due_date, status, completed_at, source, notes, created_at, updated_at, deleted_at from commitments where user_id = $1 and deleted_at is null order by created_at;

-- name: ExportGoals :many
select id, user_id, title, description, status, target_date, sort_order, created_at, updated_at, deleted_at from goals where user_id = $1 and deleted_at is null order by sort_order;

-- name: ExportGoalCheckins :many
select id, user_id, goal_id, month, text, created_at, updated_at, deleted_at from goal_checkins where user_id = $1 and deleted_at is null order by goal_id, month;

-- name: ExportWins :many
select id, user_id, text, date, impact, goal_id, entry_id, tags, created_at, updated_at, deleted_at from wins where user_id = $1 and deleted_at is null order by date, created_at;

-- name: ExportWeeklyReviews :many
select id, user_id, week_start, completed_at, notes, stats, created_at, updated_at, deleted_at from weekly_reviews where user_id = $1 and deleted_at is null order by week_start;

-- name: ImportPerson :exec
insert into people (id, user_id, name, role, notes, archived, created_at)
values (@id, @user_id, @name, @role, @notes, @archived, @created_at);

-- name: ImportEntry :exec
insert into entries (id, user_id, date, text, notes, tags, goal_id, commitment_id, estimate_min, status, park_until, sort_order, completed_at, created_at)
values (@id, @user_id, @date, @text, @notes, @tags, @goal_id, @commitment_id, @estimate_min, @status, @park_until, @sort_order, @completed_at, @created_at);

-- name: ImportEntryPerson :exec
insert into entry_people (entry_id, person_id) values (@entry_id, @person_id)
on conflict do nothing;

-- name: ImportCommitment :exec
insert into commitments (id, user_id, person_id, direction, text, due_date, status, completed_at, source, notes, created_at)
values (@id, @user_id, @person_id, @direction, @text, @due_date, @status, @completed_at, @source, @notes, @created_at);

-- name: ImportGoal :exec
insert into goals (id, user_id, title, description, status, target_date, sort_order, created_at)
values (@id, @user_id, @title, @description, @status, @target_date, @sort_order, @created_at);

-- name: ImportGoalCheckin :exec
insert into goal_checkins (id, user_id, goal_id, month, text, created_at)
values (@id, @user_id, @goal_id, @month, @text, @created_at)
on conflict (goal_id, month) where deleted_at is null do nothing;

-- name: ImportWin :exec
insert into wins (id, user_id, text, date, impact, goal_id, entry_id, tags, created_at)
values (@id, @user_id, @text, @date, @impact, @goal_id, @entry_id, @tags, @created_at);

-- name: ImportWeeklyReview :exec
insert into weekly_reviews (id, user_id, week_start, completed_at, notes, stats, created_at)
values (@id, @user_id, @week_start, @completed_at, @notes, @stats, @created_at)
on conflict (user_id, week_start) do nothing;

-- name: NextGoalSortOrder :one
select coalesce(max(sort_order) + 1, 0)::int from goals where user_id = @user_id and deleted_at is null;

-- name: ExportWorkSessions :many
select s.id, s.user_id, s.entry_id, s.started_at, s.ended_at, s.created_at from work_sessions s
join entries e on e.id = s.entry_id and e.deleted_at is null
where s.user_id = $1 and s.deleted_at is null order by s.started_at;

-- name: ExportClockPeriods :many
select id, user_id, started_at, ended_at, created_at from clock_periods where user_id = $1 order by started_at;

-- Time that overlaps time already on the account is skipped instead of failing
-- the import.
-- name: ImportWorkSession :exec
insert into work_sessions (id, user_id, entry_id, started_at, ended_at, created_at)
values (@id, @user_id, @entry_id, @started_at, @ended_at, @created_at)
on conflict do nothing;

-- name: ImportClockPeriod :exec
insert into clock_periods (id, user_id, started_at, ended_at, created_at)
values (@id, @user_id, @started_at, @ended_at, @created_at)
on conflict do nothing;

-- Every id the account already holds, so an import can tell what it has.
-- name: AccountIDs :many
select id, (deleted_at is not null)::bool as deleted from people where people.user_id = @user_id
union all select id, deleted_at is not null from commitments where commitments.user_id = @user_id
union all select id, deleted_at is not null from goals where goals.user_id = @user_id
union all select id, deleted_at is not null from goal_checkins where goal_checkins.user_id = @user_id
union all select id, deleted_at is not null from entries where entries.user_id = @user_id
union all select id, deleted_at is not null from wins where wins.user_id = @user_id
union all select id, deleted_at is not null from weekly_reviews where weekly_reviews.user_id = @user_id
union all select id, deleted_at is not null from work_sessions where work_sessions.user_id = @user_id
union all select id, false from clock_periods where clock_periods.user_id = @user_id;
