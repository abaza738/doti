-- name: ListWins :many
select w.id, w.text, w.date, w.impact, g.id as goal_id, le.id as log_entry_id, w.tags, w.created_at, w.updated_at
from wins w
left join goals g on g.id = w.goal_id and g.deleted_at is null
left join log_entries le on le.id = w.log_entry_id and le.deleted_at is null
where w.user_id = @user_id and w.deleted_at is null
  and (sqlc.narg(date_from)::date is null or w.date >= sqlc.narg(date_from))
  and (sqlc.narg(date_to)::date is null or w.date <= sqlc.narg(date_to))
  and (sqlc.narg(tag)::text is null or sqlc.narg(tag) = any(w.tags))
  and (sqlc.narg(goal_id)::uuid is null or g.id = sqlc.narg(goal_id))
  and (not @no_goal::bool or g.id is null)
order by w.date desc, w.created_at desc, w.id desc
limit @lim offset @off;

-- name: GetWin :one
select w.id, w.text, w.date, w.impact, g.id as goal_id, le.id as log_entry_id, w.tags, w.created_at, w.updated_at
from wins w
left join goals g on g.id = w.goal_id and g.deleted_at is null
left join log_entries le on le.id = w.log_entry_id and le.deleted_at is null
where w.id = @id and w.user_id = @user_id and w.deleted_at is null;

-- name: CreateWin :one
insert into wins (user_id, text, date, impact, goal_id, log_entry_id, tags)
select @user_id, @text, @date, sqlc.narg(impact), sqlc.narg(goal_id), sqlc.narg(log_entry_id), @tags
where (sqlc.narg(goal_id)::uuid is null or exists (
        select 1 from goals g where g.id = sqlc.narg(goal_id) and g.user_id = @user_id and g.deleted_at is null))
  and (sqlc.narg(log_entry_id)::uuid is null or exists (
        select 1 from log_entries le where le.id = sqlc.narg(log_entry_id) and le.user_id = @user_id and le.deleted_at is null))
returning id;

-- name: UpdateWin :execrows
update wins set text = @text, date = @date, impact = sqlc.narg(impact), goal_id = sqlc.narg(goal_id), tags = @tags
where id = @id::uuid and user_id = @user_id::uuid and deleted_at is null
  and (sqlc.narg(goal_id)::uuid is null or exists (
        select 1 from goals g where g.id = sqlc.narg(goal_id) and g.user_id = @user_id and g.deleted_at is null));

-- name: GoalExists :one
select exists (select 1 from goals where id = @id and user_id = @user_id and deleted_at is null);

-- name: SoftDeleteWin :execrows
update wins set deleted_at = now() where id = @id and user_id = @user_id and deleted_at is null;

-- name: RestoreWin :execrows
update wins set deleted_at = null where id = @id and user_id = @user_id and deleted_at is not null;

-- name: LiveWinForLogEntry :one
select exists (select 1 from wins where log_entry_id = @log_entry_id and deleted_at is null);

-- name: ListWeeklyReviews :many
select id, week_start, completed_at, notes, stats, created_at, updated_at from weekly_reviews
where user_id = @user_id and deleted_at is null
order by week_start desc
limit @lim offset @off;

-- name: GetWeeklyReview :one
select id, week_start, completed_at, notes, stats, created_at, updated_at from weekly_reviews
where id = @id and user_id = @user_id and deleted_at is null;

-- name: GetWeeklyReviewByWeek :one
select id, week_start, completed_at, notes, stats, created_at, updated_at from weekly_reviews
where week_start = @week_start and user_id = @user_id and deleted_at is null;

-- name: CompleteWeeklyReview :one
insert into weekly_reviews (user_id, week_start, completed_at, notes, stats)
values (@user_id, @week_start, now(), sqlc.narg(notes), @stats)
on conflict (user_id, week_start) do update
  set completed_at = now(), notes = excluded.notes, stats = excluded.stats, deleted_at = null
returning id;

-- name: UpdateWeeklyReviewNotes :execrows
update weekly_reviews set notes = sqlc.narg(notes) where id = @id and user_id = @user_id and deleted_at is null;

-- name: SoftDeleteWeeklyReview :execrows
update weekly_reviews set deleted_at = now() where id = @id and user_id = @user_id and deleted_at is null;

-- name: RestoreWeeklyReview :execrows
update weekly_reviews set deleted_at = null where id = @id and user_id = @user_id and deleted_at is not null;

-- name: WeekStats :one
select
  (select count(*) from log_entries le where le.user_id = @user_id and le.deleted_at is null
     and le.date between @date_from and @date_to)::int as log_entries,
  (select count(*) from commitments c where c.user_id = @user_id and c.deleted_at is null and c.status = 'done'
     and c.completed_at >= @ts_from::timestamptz and c.completed_at < @ts_to::timestamptz)::int as commitments_completed,
  (select count(*) from commitments c where c.user_id = @user_id and c.deleted_at is null and c.status = 'open'
     and c.direction = 'i_owe')::int as open_i_owe,
  (select count(*) from commitments c where c.user_id = @user_id and c.deleted_at is null and c.status = 'open'
     and c.direction = 'they_owe')::int as open_they_owe,
  (select count(*) from wins w where w.user_id = @user_id and w.deleted_at is null
     and w.date between @date_from and @date_to)::int as wins_added,
  (select count(distinct gc.goal_id) from goal_checkins gc join goals g on g.id = gc.goal_id and g.deleted_at is null
     where gc.user_id = @user_id and gc.deleted_at is null
     and gc.updated_at >= @ts_from::timestamptz and gc.updated_at < @ts_to::timestamptz)::int as goals_checked_in;

-- name: Badges :one
select
  (select count(*) from commitments c where c.user_id = @user_id and c.deleted_at is null and c.status = 'open'
     and c.direction = 'i_owe' and c.due_date < @today::date)::int as overdue_i_owe,
  (select count(*) from goals g where g.user_id = @user_id and g.deleted_at is null and g.status = 'active'
     and not exists (select 1 from goal_checkins gc where gc.goal_id = g.id and gc.deleted_at is null
                     and gc.month = @month::text))::int as goals_missing_checkin,
  exists (select 1 from weekly_reviews r where r.user_id = @user_id and r.deleted_at is null
          and r.week_start = @week_start::date and r.completed_at is not null) as review_done,
  (select count(*) from tasks t where t.user_id = @user_id and t.deleted_at is null and t.status = 'open'
     and t.planned_for < @today::date)::int as tasks_leftover;

-- name: DigestItems :many
select c.id, c.direction, c.text, c.due_date, p.name as person_name
from commitments c join people p on p.id = c.person_id
where c.user_id = @user_id and c.deleted_at is null and c.status = 'open'
  and ((c.direction = 'i_owe' and c.due_date <= @today::date)
    or (c.direction = 'they_owe' and c.due_date < @today::date))
order by c.direction, c.due_date, c.created_at;
