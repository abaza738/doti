-- Task rows carry their time: total_seconds over all sessions, today_seconds
-- clipped to the user's local day [day_from, day_to). A running session counts up to @now.

-- name: ListTasks :many
select t.id, t.title, t.notes, t.tags, t.goal_id, t.commitment_id, t.log_entry_id, t.estimate_min, t.status,
  t.planned_for, t.park_until, t.sort_order, t.completed_at, t.created_at, t.updated_at,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), '-infinity', 'infinity'))
            from task_sessions s where s.task_id = t.id and s.deleted_at is null), 0)::int as total_seconds,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from task_sessions s where s.task_id = t.id and s.deleted_at is null), 0)::int as today_seconds,
  rs.started_at as running_since
from tasks t
left join task_sessions rs on rs.task_id = t.id and rs.ended_at is null and rs.deleted_at is null
where t.user_id = @user_id and t.deleted_at is null
  and (sqlc.narg(status)::text is null or t.status = sqlc.narg(status))
order by t.planned_for desc, t.sort_order, t.created_at, t.id
limit @lim offset @off;

-- name: GetTask :one
select t.id, t.title, t.notes, t.tags, t.goal_id, t.commitment_id, t.log_entry_id, t.estimate_min, t.status,
  t.planned_for, t.park_until, t.sort_order, t.completed_at, t.created_at, t.updated_at,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), '-infinity', 'infinity'))
            from task_sessions s where s.task_id = t.id and s.deleted_at is null), 0)::int as total_seconds,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from task_sessions s where s.task_id = t.id and s.deleted_at is null), 0)::int as today_seconds,
  rs.started_at as running_since
from tasks t
left join task_sessions rs on rs.task_id = t.id and rs.ended_at is null and rs.deleted_at is null
where t.id = @id and t.user_id = @user_id and t.deleted_at is null;

-- name: CreateTask :one
insert into tasks (user_id, title, notes, tags, goal_id, commitment_id, estimate_min, planned_for, sort_order)
select @user_id, @title, sqlc.narg(notes), @tags, sqlc.narg(goal_id), sqlc.narg(commitment_id), sqlc.narg(estimate_min), @planned_for,
  coalesce((select max(x.sort_order) + 1 from tasks x where x.user_id = @user_id and x.deleted_at is null and x.planned_for = @planned_for), 0)
where (sqlc.narg(goal_id)::uuid is null or exists (
        select 1 from goals g where g.id = sqlc.narg(goal_id) and g.user_id = @user_id and g.deleted_at is null))
  and (sqlc.narg(commitment_id)::uuid is null or exists (
        select 1 from commitments c where c.id = sqlc.narg(commitment_id) and c.user_id = @user_id and c.deleted_at is null))
returning id;

-- name: UpdateTask :execrows
update tasks set title = @title, notes = sqlc.narg(notes), tags = @tags, goal_id = sqlc.narg(goal_id),
  commitment_id = sqlc.narg(commitment_id), estimate_min = sqlc.narg(estimate_min), planned_for = @planned_for
where id = @id::uuid and user_id = @user_id::uuid and deleted_at is null
  and (sqlc.narg(goal_id)::uuid is null or exists (
        select 1 from goals g where g.id = sqlc.narg(goal_id) and g.user_id = @user_id and g.deleted_at is null))
  and (sqlc.narg(commitment_id)::uuid is null or exists (
        select 1 from commitments c where c.id = sqlc.narg(commitment_id) and c.user_id = @user_id and c.deleted_at is null));

-- name: LockTask :one
select status, planned_for, title, tags from tasks where id = @id and user_id = @user_id and deleted_at is null for update;

-- name: SetTaskState :exec
update tasks set status = @status, completed_at = sqlc.narg(completed_at), park_until = sqlc.narg(park_until),
  planned_for = @planned_for, log_entry_id = coalesce(sqlc.narg(log_entry_id), log_entry_id)
where id = @id and user_id = @user_id;

-- name: GetOpenSession :one
select id, task_id, started_at from task_sessions
where user_id = @user_id and ended_at is null and deleted_at is null;

-- name: EndSession :exec
update task_sessions set ended_at = @ended_at where id = @id;

-- name: PauseActiveTask :exec
update tasks set status = 'open' where user_id = @user_id and status = 'active' and deleted_at is null;

-- name: OpenSession :exec
insert into task_sessions (user_id, task_id, started_at) values (@user_id, @task_id, @started_at);

-- name: ReorderTasks :execrows
update tasks set sort_order = array_position(@ids::uuid[], id)
where user_id = @user_id and deleted_at is null and id = any(@ids::uuid[]);

-- Its sessions go with it, so their time can be used again; restore brings back the same ones.
-- name: SoftDeleteTask :execrows
with s as (
  update task_sessions set ended_at = coalesce(task_sessions.ended_at, @now::timestamptz), deleted_at = now()
  where task_sessions.task_id = @id::uuid and task_sessions.user_id = @user_id::uuid
    and task_sessions.deleted_at is null
)
update tasks set deleted_at = now(), status = case when tasks.status = 'active' then 'open' else tasks.status end
where tasks.id = @id::uuid and tasks.user_id = @user_id::uuid and tasks.deleted_at is null;

-- name: RestoreTask :execrows
with t as (
  select tasks.id, tasks.deleted_at from tasks where tasks.id = @id::uuid and tasks.user_id = @user_id::uuid and tasks.deleted_at is not null
), s as (
  update task_sessions set deleted_at = null from t where task_sessions.task_id = t.id and task_sessions.deleted_at = t.deleted_at
)
update tasks set deleted_at = null where tasks.id in (select t.id from t);

-- name: GetOpenClock :one
select id, started_at from clock_periods where user_id = @user_id and ended_at is null;

-- name: ClockIn :one
insert into clock_periods (user_id, started_at) values (@user_id, @started_at) returning id, started_at;

-- name: EnsureClockedIn :exec
insert into clock_periods (user_id, started_at) values (@user_id, @started_at) on conflict do nothing;

-- name: EndClock :exec
update clock_periods set ended_at = @ended_at where id = @id;

-- name: ListNowTasks :many
select t.id, t.title, t.notes, t.tags, t.goal_id, t.commitment_id, t.log_entry_id, t.estimate_min, t.status,
  t.planned_for, t.park_until, t.sort_order, t.completed_at, t.created_at, t.updated_at,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), '-infinity', 'infinity'))
            from task_sessions s where s.task_id = t.id and s.deleted_at is null), 0)::int as total_seconds,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from task_sessions s where s.task_id = t.id and s.deleted_at is null), 0)::int as today_seconds,
  rs.started_at as running_since
from tasks t
left join task_sessions rs on rs.task_id = t.id and rs.ended_at is null and rs.deleted_at is null
where t.user_id = @user_id and t.deleted_at is null
  and (t.status = 'active'
    or (t.status = 'open' and t.planned_for <= @today::date)
    or (t.status = 'parked' and t.park_until <= @today::date)
    or (t.status = 'done' and t.completed_at >= @day_from::timestamptz and t.completed_at < @day_to::timestamptz))
order by t.planned_for, t.sort_order, t.created_at, t.id;

-- name: SecondsToday :one
select
  coalesce((select sum(overlap_seconds(c.started_at, coalesce(c.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from clock_periods c where c.user_id = @user_id), 0)::int as clocked,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from task_sessions s join tasks t on t.id = s.task_id and t.deleted_at is null
            where s.user_id = @user_id and s.deleted_at is null), 0)::int as tracked;

-- name: ListTaskSessions :many
select id, task_id, started_at, ended_at from task_sessions
where task_id = @task_id and user_id = @user_id and deleted_at is null
order by started_at desc;

-- name: GetTaskSession :one
select id, task_id, started_at, ended_at from task_sessions
where id = @id and user_id = @user_id and deleted_at is null;

-- name: AddTaskSession :one
insert into task_sessions (user_id, task_id, started_at, ended_at)
select @user_id, t.id, @started_at, @ended_at::timestamptz from tasks t
where t.id = @task_id and t.user_id = @user_id and t.deleted_at is null
returning id, task_id, started_at, ended_at;

-- name: UpdateTaskSession :execrows
update task_sessions set started_at = @started_at, ended_at = sqlc.narg(ended_at)
where id = @id and user_id = @user_id and deleted_at is null;

-- Only finished sessions can be deleted; a running one ends with its task.
-- name: SoftDeleteTaskSession :execrows
update task_sessions set deleted_at = now() where id = @id and user_id = @user_id and deleted_at is null and ended_at is not null;

-- name: RestoreTaskSession :execrows
update task_sessions set deleted_at = null where id = @id and user_id = @user_id and deleted_at is not null;
