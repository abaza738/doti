-- Entry rows carry their time: total_seconds over all sessions, today_seconds
-- clipped to the user's local day [day_from, day_to). A running session counts up to @now.

-- name: ListEntries :many
select e.id, e.date, e.text, e.notes, e.tags, g.id as goal_id, c.id as commitment_id, e.estimate_min, e.status,
  e.park_until, e.sort_order, e.completed_at, e.created_at, e.updated_at,
  coalesce((select array_agg(ep.person_id order by p.name)
            from entry_people ep join people p on p.id = ep.person_id and p.deleted_at is null
            where ep.entry_id = e.id), '{}')::uuid[] as person_ids,
  win.id as win_id,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), '-infinity', 'infinity'))
            from work_sessions s where s.entry_id = e.id and s.deleted_at is null), 0)::int as total_seconds,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from work_sessions s where s.entry_id = e.id and s.deleted_at is null), 0)::int as today_seconds,
  rs.started_at as running_since
from entries e
left join goals g on g.id = e.goal_id and g.deleted_at is null
left join commitments c on c.id = e.commitment_id and c.deleted_at is null
left join wins win on win.entry_id = e.id and win.deleted_at is null
left join work_sessions rs on rs.entry_id = e.id and rs.ended_at is null and rs.deleted_at is null
where e.user_id = @user_id and e.deleted_at is null
  and (sqlc.narg(status)::text is null or e.status = sqlc.narg(status))
  and (sqlc.narg(date_from)::date is null or e.date >= sqlc.narg(date_from))
  and (sqlc.narg(date_to)::date is null or e.date <= sqlc.narg(date_to))
  and (sqlc.narg(tag)::text is null or sqlc.narg(tag) = any(e.tags))
  and (sqlc.narg(person_id)::uuid is null or exists (
        select 1 from entry_people x where x.entry_id = e.id and x.person_id = sqlc.narg(person_id)))
order by e.date desc, coalesce(e.completed_at, e.created_at) desc, e.id desc
limit @lim offset @off;

-- name: GetEntry :one
select e.id, e.date, e.text, e.notes, e.tags, g.id as goal_id, c.id as commitment_id, e.estimate_min, e.status,
  e.park_until, e.sort_order, e.completed_at, e.created_at, e.updated_at,
  coalesce((select array_agg(ep.person_id order by p.name)
            from entry_people ep join people p on p.id = ep.person_id and p.deleted_at is null
            where ep.entry_id = e.id), '{}')::uuid[] as person_ids,
  win.id as win_id,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), '-infinity', 'infinity'))
            from work_sessions s where s.entry_id = e.id and s.deleted_at is null), 0)::int as total_seconds,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from work_sessions s where s.entry_id = e.id and s.deleted_at is null), 0)::int as today_seconds,
  rs.started_at as running_since
from entries e
left join goals g on g.id = e.goal_id and g.deleted_at is null
left join commitments c on c.id = e.commitment_id and c.deleted_at is null
left join wins win on win.entry_id = e.id and win.deleted_at is null
left join work_sessions rs on rs.entry_id = e.id and rs.ended_at is null and rs.deleted_at is null
where e.id = @id and e.user_id = @user_id and e.deleted_at is null;

-- What Now shows: unfinished entries due by today, and everything done today.
-- name: ListNowEntries :many
select e.id, e.date, e.text, e.notes, e.tags, g.id as goal_id, c.id as commitment_id, e.estimate_min, e.status,
  e.park_until, e.sort_order, e.completed_at, e.created_at, e.updated_at,
  coalesce((select array_agg(ep.person_id order by p.name)
            from entry_people ep join people p on p.id = ep.person_id and p.deleted_at is null
            where ep.entry_id = e.id), '{}')::uuid[] as person_ids,
  win.id as win_id,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), '-infinity', 'infinity'))
            from work_sessions s where s.entry_id = e.id and s.deleted_at is null), 0)::int as total_seconds,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from work_sessions s where s.entry_id = e.id and s.deleted_at is null), 0)::int as today_seconds,
  rs.started_at as running_since
from entries e
left join goals g on g.id = e.goal_id and g.deleted_at is null
left join commitments c on c.id = e.commitment_id and c.deleted_at is null
left join wins win on win.entry_id = e.id and win.deleted_at is null
left join work_sessions rs on rs.entry_id = e.id and rs.ended_at is null and rs.deleted_at is null
where e.user_id = @user_id and e.deleted_at is null
  and (e.status = 'active'
    or (e.status = 'open' and e.date <= @today::date)
    or (e.status = 'parked' and e.park_until <= @today::date)
    or (e.status = 'done' and e.date = @today::date))
order by e.date, e.sort_order, e.created_at, e.id;

-- name: CreateEntry :one
insert into entries (user_id, date, text, notes, tags, goal_id, commitment_id, estimate_min, status, sort_order)
select @user_id, @date, @text, sqlc.narg(notes), @tags, sqlc.narg(goal_id), sqlc.narg(commitment_id), sqlc.narg(estimate_min), @status,
  coalesce((select max(x.sort_order) + 1 from entries x where x.user_id = @user_id and x.deleted_at is null and x.date = @date), 0)
where (sqlc.narg(goal_id)::uuid is null or exists (
        select 1 from goals g where g.id = sqlc.narg(goal_id) and g.user_id = @user_id and g.deleted_at is null))
  and (sqlc.narg(commitment_id)::uuid is null or exists (
        select 1 from commitments c where c.id = sqlc.narg(commitment_id) and c.user_id = @user_id and c.deleted_at is null))
returning id;

-- name: UpdateEntry :execrows
update entries set date = @date, text = @text, notes = sqlc.narg(notes), tags = @tags, goal_id = sqlc.narg(goal_id),
  commitment_id = sqlc.narg(commitment_id), estimate_min = sqlc.narg(estimate_min)
where id = @id::uuid and user_id = @user_id::uuid and deleted_at is null
  and (sqlc.narg(goal_id)::uuid is null or exists (
        select 1 from goals g where g.id = sqlc.narg(goal_id) and g.user_id = @user_id and g.deleted_at is null))
  and (sqlc.narg(commitment_id)::uuid is null or exists (
        select 1 from commitments c where c.id = sqlc.narg(commitment_id) and c.user_id = @user_id and c.deleted_at is null));

-- name: ClearEntryPeople :exec
delete from entry_people where entry_id = @entry_id;

-- name: AddEntryPeople :execrows
insert into entry_people (entry_id, person_id)
select @entry_id, p.id from people p
where p.id = any(@person_ids::uuid[]) and p.user_id = @user_id and p.deleted_at is null
on conflict do nothing;

-- name: LockEntry :one
select status, date from entries where id = @id and user_id = @user_id and deleted_at is null for update;

-- name: SetEntryState :exec
update entries set status = @status, completed_at = sqlc.narg(completed_at), park_until = sqlc.narg(park_until), date = @date
where id = @id and user_id = @user_id;

-- name: GetOpenSession :one
select id, entry_id, started_at from work_sessions
where user_id = @user_id and ended_at is null and deleted_at is null;

-- name: EndSession :exec
update work_sessions set ended_at = @ended_at where id = @id;

-- name: PauseActiveEntry :exec
update entries set status = 'open' where user_id = @user_id and status = 'active' and deleted_at is null;

-- name: OpenSession :exec
insert into work_sessions (user_id, entry_id, started_at) values (@user_id, @entry_id, @started_at);

-- name: ReorderEntries :execrows
update entries set sort_order = array_position(@ids::uuid[], id)
where user_id = @user_id and deleted_at is null and id = any(@ids::uuid[]);

-- Its sessions go with it, so their time can be used again; restore brings back the same ones.
-- name: SoftDeleteEntry :execrows
with s as (
  update work_sessions set ended_at = coalesce(work_sessions.ended_at, @now::timestamptz), deleted_at = now()
  where work_sessions.entry_id = @id::uuid and work_sessions.user_id = @user_id::uuid
    and work_sessions.deleted_at is null
)
update entries set deleted_at = now(), status = case when entries.status = 'active' then 'open' else entries.status end
where entries.id = @id::uuid and entries.user_id = @user_id::uuid and entries.deleted_at is null;

-- name: RestoreEntry :execrows
with t as (
  select entries.id, entries.deleted_at from entries where entries.id = @id::uuid and entries.user_id = @user_id::uuid and entries.deleted_at is not null
), s as (
  update work_sessions set deleted_at = null from t where work_sessions.entry_id = t.id and work_sessions.deleted_at = t.deleted_at
)
update entries set deleted_at = null where entries.id in (select t.id from t);

-- name: GetOpenClock :one
select id, started_at from clock_periods where user_id = @user_id and ended_at is null;

-- name: ClockIn :one
insert into clock_periods (user_id, started_at) values (@user_id, @started_at) returning id, started_at;

-- name: EnsureClockedIn :exec
insert into clock_periods (user_id, started_at) values (@user_id, @started_at) on conflict do nothing;

-- name: EndClock :exec
update clock_periods set ended_at = @ended_at where id = @id;

-- name: SecondsToday :one
select
  coalesce((select sum(overlap_seconds(c.started_at, coalesce(c.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from clock_periods c where c.user_id = @user_id), 0)::int as clocked,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, @now::timestamptz), @day_from::timestamptz, @day_to::timestamptz))
            from work_sessions s join entries e on e.id = s.entry_id and e.deleted_at is null
            where s.user_id = @user_id and s.deleted_at is null), 0)::int as tracked;

-- name: ListWorkSessions :many
select id, entry_id, started_at, ended_at from work_sessions
where entry_id = @entry_id and user_id = @user_id and deleted_at is null
order by started_at desc;

-- name: GetWorkSession :one
select id, entry_id, started_at, ended_at from work_sessions
where id = @id and user_id = @user_id and deleted_at is null;

-- name: AddWorkSession :one
insert into work_sessions (user_id, entry_id, started_at, ended_at)
select @user_id, e.id, @started_at, @ended_at::timestamptz from entries e
where e.id = @entry_id and e.user_id = @user_id and e.deleted_at is null
returning id, entry_id, started_at, ended_at;

-- name: UpdateWorkSession :execrows
update work_sessions set started_at = @started_at, ended_at = sqlc.narg(ended_at)
where id = @id and user_id = @user_id and deleted_at is null;

-- Only finished sessions can be deleted; a running one ends with its entry.
-- name: SoftDeleteWorkSession :execrows
update work_sessions set deleted_at = now() where id = @id and user_id = @user_id and deleted_at is null and ended_at is not null;

-- name: RestoreWorkSession :execrows
update work_sessions set deleted_at = null where id = @id and user_id = @user_id and deleted_at is not null;

-- name: LogCountsByDay :many
select date, count(*)::int as count from entries
where user_id = @user_id and deleted_at is null and status = 'done' and date between @date_from and @date_to
group by date order by date;

-- name: ListTags :many
select distinct t::text as tag from (
  select unnest(e.tags) as t from entries e where e.user_id = @user_id::uuid and e.deleted_at is null
  union
  select unnest(w.tags) from wins w where w.user_id = @user_id::uuid and w.deleted_at is null
) x order by 1;
