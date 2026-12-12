-- name: ExportPeople :many
select id, user_id, name, role, notes, archived, created_at, updated_at, deleted_at from people where user_id = $1 and deleted_at is null order by created_at;

-- name: ExportLogEntries :many
select id, user_id, date, text, tags, created_at, updated_at, deleted_at from log_entries where user_id = $1 and deleted_at is null order by date, created_at;

-- name: ExportLogEntryPeople :many
select lep.log_entry_id, lep.person_id from log_entry_people lep
join log_entries le on le.id = lep.log_entry_id and le.deleted_at is null
join people p on p.id = lep.person_id and p.deleted_at is null
where le.user_id = $1;

-- name: ExportCommitments :many
select id, user_id, person_id, direction, text, due_date, status, completed_at, source, notes, created_at, updated_at, deleted_at from commitments where user_id = $1 and deleted_at is null order by created_at;

-- name: ExportGoals :many
select id, user_id, title, description, status, target_date, sort_order, created_at, updated_at, deleted_at from goals where user_id = $1 and deleted_at is null order by sort_order;

-- name: ExportGoalCheckins :many
select id, user_id, goal_id, month, text, created_at, updated_at, deleted_at from goal_checkins where user_id = $1 and deleted_at is null order by goal_id, month;

-- name: ExportWins :many
select id, user_id, text, date, impact, goal_id, log_entry_id, tags, created_at, updated_at, deleted_at from wins where user_id = $1 and deleted_at is null order by date, created_at;

-- name: ExportWeeklyReviews :many
select id, user_id, week_start, completed_at, notes, stats, created_at, updated_at, deleted_at from weekly_reviews where user_id = $1 and deleted_at is null order by week_start;

-- name: ImportPerson :exec
insert into people (id, user_id, name, role, notes, archived, created_at)
values (@id, @user_id, @name, @role, @notes, @archived, @created_at);

-- name: ImportLogEntry :exec
insert into log_entries (id, user_id, date, text, tags, created_at)
values (@id, @user_id, @date, @text, @tags, @created_at);

-- name: ImportLogEntryPerson :exec
insert into log_entry_people (log_entry_id, person_id) values (@log_entry_id, @person_id)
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
insert into wins (id, user_id, text, date, impact, goal_id, log_entry_id, tags, created_at)
values (@id, @user_id, @text, @date, @impact, @goal_id, @log_entry_id, @tags, @created_at);

-- name: ImportWeeklyReview :exec
insert into weekly_reviews (id, user_id, week_start, completed_at, notes, stats, created_at)
values (@id, @user_id, @week_start, @completed_at, @notes, @stats, @created_at)
on conflict (user_id, week_start) do nothing;

-- name: NextGoalSortOrder :one
select coalesce(max(sort_order) + 1, 0)::int from goals where user_id = @user_id and deleted_at is null;

-- name: ExportTasks :many
select id, user_id, title, notes, tags, goal_id, commitment_id, log_entry_id, estimate_min, status, planned_for, park_until, sort_order, completed_at, created_at
from tasks where user_id = $1 and deleted_at is null order by planned_for, sort_order;

-- name: ExportTaskSessions :many
select s.id, s.user_id, s.task_id, s.started_at, s.ended_at, s.created_at from task_sessions s
join tasks t on t.id = s.task_id and t.deleted_at is null
where s.user_id = $1 and s.deleted_at is null order by s.started_at;

-- name: ExportClockPeriods :many
select id, user_id, started_at, ended_at, created_at from clock_periods where user_id = $1 order by started_at;

-- name: ImportTask :exec
insert into tasks (id, user_id, title, notes, tags, goal_id, commitment_id, log_entry_id, estimate_min, status, planned_for, park_until, sort_order, completed_at, created_at)
values (@id, @user_id, @title, @notes, @tags, @goal_id, @commitment_id, @log_entry_id, @estimate_min, @status, @planned_for, @park_until, @sort_order, @completed_at, @created_at);

-- Time that overlaps time already on the account is skipped, so importing a
-- file twice does not fail.
-- name: ImportTaskSession :exec
insert into task_sessions (id, user_id, task_id, started_at, ended_at, created_at)
values (@id, @user_id, @task_id, @started_at, @ended_at, @created_at)
on conflict do nothing;

-- name: ImportClockPeriod :exec
insert into clock_periods (id, user_id, started_at, ended_at, created_at)
values (@id, @user_id, @started_at, @ended_at, @created_at)
on conflict do nothing;
