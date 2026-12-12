-- name: SearchEntries :many
select id, date, text, status from entries
where user_id = @user_id and deleted_at is null and status <> 'dropped' and search @@ to_tsquery('simple', @q::text)
order by (status <> 'done') desc, date desc, created_at desc limit @lim;

-- name: SearchCommitments :many
select c.id, c.text, c.direction, c.status, c.person_id, p.name as person_name from commitments c
join people p on p.id = c.person_id
where c.user_id = @user_id and c.deleted_at is null and c.search @@ to_tsquery('simple', @q::text)
order by (c.status = 'open') desc, c.created_at desc limit @lim;

-- name: SearchPeople :many
select id, name, role from people
where user_id = @user_id and deleted_at is null and search @@ to_tsquery('simple', @q::text)
order by lower(name) limit @lim;

-- name: SearchGoals :many
select id, title, status from goals
where user_id = @user_id and deleted_at is null and search @@ to_tsquery('simple', @q::text)
order by (status = 'active') desc, sort_order limit @lim;

-- name: SearchCheckins :many
select gc.id, gc.goal_id, gc.month, gc.text, g.title as goal_title from goal_checkins gc
join goals g on g.id = gc.goal_id and g.deleted_at is null
where gc.user_id = @user_id and gc.deleted_at is null and gc.search @@ to_tsquery('simple', @q::text)
order by gc.month desc limit @lim;

-- name: SearchWins :many
select id, text, date, impact from wins
where user_id = @user_id and deleted_at is null and search @@ to_tsquery('simple', @q::text)
order by date desc limit @lim;
