-- name: ListGoals :many
select g.id, g.title, g.description, g.status, g.target_date, g.sort_order, g.created_at, g.updated_at,
  (select count(*) from wins w where w.goal_id = g.id and w.deleted_at is null)::int as win_count,
  coalesce((select json_agg(json_build_object(
              'id', gc.id, 'goalId', gc.goal_id, 'month', gc.month, 'text', gc.text,
              'createdAt', gc.created_at, 'updatedAt', gc.updated_at) order by gc.month desc)
            from goal_checkins gc where gc.goal_id = g.id and gc.deleted_at is null), '[]')::json as checkins
from goals g
where g.user_id = @user_id and g.deleted_at is null
  and (sqlc.narg(status)::text is null or g.status = sqlc.narg(status))
order by (g.status = 'active') desc, g.sort_order, g.created_at, g.id
limit @lim offset @off;

-- name: GetGoal :one
select g.id, g.title, g.description, g.status, g.target_date, g.sort_order, g.created_at, g.updated_at,
  (select count(*) from wins w where w.goal_id = g.id and w.deleted_at is null)::int as win_count,
  coalesce((select json_agg(json_build_object(
              'id', gc.id, 'goalId', gc.goal_id, 'month', gc.month, 'text', gc.text,
              'createdAt', gc.created_at, 'updatedAt', gc.updated_at) order by gc.month desc)
            from goal_checkins gc where gc.goal_id = g.id and gc.deleted_at is null), '[]')::json as checkins
from goals g
where g.id = @id and g.user_id = @user_id and g.deleted_at is null;

-- name: CreateGoal :one
insert into goals (user_id, title, description, status, target_date, sort_order)
values (@user_id, @title, sqlc.narg(description), @status, sqlc.narg(target_date),
  coalesce((select max(sort_order) + 1 from goals where user_id = @user_id and deleted_at is null), 0))
returning id;

-- name: UpdateGoal :execrows
update goals set title = @title, description = sqlc.narg(description), status = @status,
  target_date = sqlc.narg(target_date), sort_order = @sort_order
where id = @id and user_id = @user_id and deleted_at is null;

-- name: ReorderGoals :execrows
update goals set sort_order = array_position(@ids::uuid[], id)
where user_id = @user_id and deleted_at is null and id = any(@ids::uuid[]);

-- name: SoftDeleteGoal :one
with g as (
  update goals set deleted_at = now() where goals.id = @id::uuid and goals.user_id = @user_id::uuid and goals.deleted_at is null returning goals.id
), c as (
  update goal_checkins set deleted_at = now() where goal_checkins.goal_id in (select g.id from g) and goal_checkins.deleted_at is null
)
select count(*)::bigint from g;

-- name: RestoreGoal :execrows
with g as (
  select goals.id, goals.deleted_at from goals where goals.id = @id::uuid and goals.user_id = @user_id::uuid and goals.deleted_at is not null
), c as (
  update goal_checkins gc set deleted_at = null from g where gc.goal_id = g.id and gc.deleted_at = g.deleted_at
)
update goals set deleted_at = null where goals.id in (select g.id from g);

-- name: ListCheckins :many
select gc.id, gc.goal_id, gc.month, gc.text, gc.created_at, gc.updated_at
from goal_checkins gc join goals g on g.id = gc.goal_id and g.deleted_at is null
where gc.goal_id = @goal_id and gc.user_id = @user_id and gc.deleted_at is null
order by gc.month desc
limit @lim offset @off;

-- name: GetCheckin :one
select gc.id, gc.goal_id, gc.month, gc.text, gc.created_at, gc.updated_at
from goal_checkins gc join goals g on g.id = gc.goal_id and g.deleted_at is null
where gc.id = @id and gc.goal_id = @goal_id and gc.user_id = @user_id and gc.deleted_at is null;

-- name: UpsertCheckin :one
insert into goal_checkins (user_id, goal_id, month, text)
select @user_id, g.id, @month, @text from goals g
where g.id = @goal_id and g.user_id = @user_id and g.deleted_at is null
on conflict (goal_id, month) where deleted_at is null do update set text = excluded.text
returning id;

-- name: UpdateCheckin :execrows
update goal_checkins set month = @month, text = @text
where id = @id and goal_id = @goal_id and user_id = @user_id and deleted_at is null;

-- name: SoftDeleteCheckin :execrows
update goal_checkins set deleted_at = now()
where id = @id and goal_id = @goal_id and user_id = @user_id and deleted_at is null;

-- name: RestoreCheckin :execrows
update goal_checkins gc set deleted_at = null
where gc.id = @id and gc.goal_id = @goal_id and gc.user_id = @user_id and gc.deleted_at is not null
  and exists (select 1 from goals g where g.id = gc.goal_id and g.deleted_at is null);
