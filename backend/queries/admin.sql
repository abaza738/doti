-- Usage totals for the admin page. Nothing here selects a name, an email or a text.

-- name: AdminUsers :many
select id, (created_at at time zone @tz::text)::date as day from users where deleted_at is null;

-- name: AdminActivity :many
-- What each user did per feature and day. 'added' is an entry written down, which
-- counts as activity but is no feature. What an import brought in from before the
-- sign-up is left out. Amounts are counts, and seconds for 'time' once a timer ends.
with ev as (
  select user_id, 'tasks'::text as feature, completed_at as at, 1::float8 as amount from entries
    where status = 'done' and completed_at is not null and deleted_at is null
  union all select user_id, 'log', created_at, 1 from entries where status = 'done' and completed_at is null and deleted_at is null
  union all select user_id, 'added', created_at, 1 from entries where deleted_at is null
  union all select user_id, 'time', started_at, coalesce(extract(epoch from ended_at - started_at), 0) from work_sessions where deleted_at is null
  union all select user_id, 'clock', started_at, 1 from clock_periods
  union all select user_id, 'commitments', created_at, 1 from commitments where deleted_at is null
  union all select user_id, 'goals', created_at, 1 from goals where deleted_at is null
  union all select user_id, 'goals', created_at, 1 from goal_checkins where deleted_at is null
  union all select user_id, 'wins', created_at, 1 from wins where deleted_at is null
  union all select user_id, 'reviews', completed_at, 1 from weekly_reviews where completed_at is not null and deleted_at is null
)
select ev.user_id, ev.feature, (ev.at at time zone @tz::text)::date as day, sum(ev.amount)::float8 as amount
from ev join users u on u.id = ev.user_id
where u.deleted_at is null and ev.at >= u.created_at and ev.at <= now()
group by 1, 2, 3;

-- name: AdminFollowThrough :one
with t as (
  select e.user_id, e.status = 'done' as good from entries e join users u on u.id = e.user_id
  where e.deleted_at is null and u.deleted_at is null and e.created_at >= u.created_at
    and e.date < @today::date and (e.status <> 'done' or e.completed_at is not null)
), c as (
  select c.user_id, c.status = 'done' and (c.completed_at at time zone @tz::text)::date <= c.due_date as good
  from commitments c join users u on u.id = c.user_id
  where c.deleted_at is null and u.deleted_at is null and c.created_at >= u.created_at
    and c.due_date < @today::date and c.status <> 'dropped'
)
select
  (select count(*) from t)::int as tasks, (select count(*) from t where good)::int as tasks_done,
  (select count(distinct user_id) from t)::int as tasks_people,
  (select count(*) from c)::int as commitments, (select count(*) from c where good)::int as commitments_kept,
  (select count(distinct user_id) from c)::int as commitments_people;

-- name: AdminHealth :one
select
  (select coalesce(sum(count), 0) from error_counts where day > (now() at time zone 'UTC')::date - 7)::int as errors,
  (select count(*) from clock_periods where ended_at is null and started_at < now() - interval '16 hours')::int as stuck_clocks,
  pg_database_size(current_database())::bigint as database_bytes;

-- name: AdminLastBackup :many
select finished_at from backup_runs order by finished_at desc limit 1;

-- name: CountError :exec
insert into error_counts (day, count) values ((now() at time zone 'UTC')::date, 1)
on conflict (day) do update set count = error_counts.count + 1;
