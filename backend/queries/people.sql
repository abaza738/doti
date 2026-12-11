-- name: ListPeople :many
select p.id, p.name, p.role, p.notes, p.archived, p.created_at, p.updated_at,
  (select count(*) from commitments c where c.person_id = p.id and c.deleted_at is null and c.status = 'open' and c.direction = 'i_owe')::int as open_i_owe,
  (select count(*) from commitments c where c.person_id = p.id and c.deleted_at is null and c.status = 'open' and c.direction = 'they_owe')::int as open_they_owe
from people p
where p.user_id = @user_id and p.deleted_at is null
  and (sqlc.narg(archived)::bool is null or p.archived = sqlc.narg(archived))
order by lower(p.name), p.id
limit @lim offset @off;

-- name: GetPerson :one
select p.id, p.name, p.role, p.notes, p.archived, p.created_at, p.updated_at,
  (select count(*) from commitments c where c.person_id = p.id and c.deleted_at is null and c.status = 'open' and c.direction = 'i_owe')::int as open_i_owe,
  (select count(*) from commitments c where c.person_id = p.id and c.deleted_at is null and c.status = 'open' and c.direction = 'they_owe')::int as open_they_owe
from people p
where p.id = @id and p.user_id = @user_id and p.deleted_at is null;

-- name: CreatePerson :one
insert into people (user_id, name, role, notes) values (@user_id, @name, @role, @notes)
returning id;

-- name: UpdatePerson :execrows
update people set name = @name, role = @role, notes = @notes, archived = @archived
where id = @id and user_id = @user_id and deleted_at is null;

-- name: CountPersonCommitments :one
select count(*)::int from commitments where person_id = @person_id and user_id = @user_id and deleted_at is null;

-- name: SoftDeletePerson :execrows
update people set deleted_at = now() where id = @id and user_id = @user_id and deleted_at is null;

-- name: RestorePerson :execrows
update people set deleted_at = null where id = @id and user_id = @user_id and deleted_at is not null;

-- name: ListCommitments :many
select c.id, c.person_id, p.name as person_name, c.direction, c.text, c.due_date, c.status,
  c.completed_at, c.source, c.notes, c.created_at, c.updated_at
from commitments c
join people p on p.id = c.person_id
where c.user_id = @user_id and c.deleted_at is null
  and (sqlc.narg(status)::text is null
       or (sqlc.narg(status) = 'closed' and c.status in ('done', 'dropped'))
       or c.status = sqlc.narg(status))
  and (sqlc.narg(direction)::text is null or c.direction = sqlc.narg(direction))
  and (sqlc.narg(person_id)::uuid is null or c.person_id = sqlc.narg(person_id))
  and (sqlc.narg(created_from)::timestamptz is null or c.created_at >= sqlc.narg(created_from))
  and (sqlc.narg(created_to)::timestamptz is null or c.created_at < sqlc.narg(created_to))
order by coalesce(c.status = 'open' and c.due_date < @today::date, false) desc, c.due_date asc nulls last, c.created_at asc, c.id
limit @lim offset @off;

-- name: GetCommitment :one
select c.id, c.person_id, p.name as person_name, c.direction, c.text, c.due_date, c.status,
  c.completed_at, c.source, c.notes, c.created_at, c.updated_at
from commitments c
join people p on p.id = c.person_id
where c.id = @id and c.user_id = @user_id and c.deleted_at is null;

-- name: CreateCommitment :one
insert into commitments (user_id, person_id, direction, text, due_date, status, completed_at, source, notes)
select @user_id, p.id, @direction, @text, sqlc.narg(due_date), @status,
  case when @status::text = 'open' then null else now() end, sqlc.narg(source), sqlc.narg(notes)
from people p where p.id = @person_id and p.user_id = @user_id and p.deleted_at is null
returning id;

-- name: UpdateCommitment :execrows
update commitments set
  person_id = @person_id,
  direction = @direction,
  text = @text,
  due_date = sqlc.narg(due_date),
  completed_at = case when @status::text = 'open' then null
                      when status = @status::text then completed_at
                      else now() end,
  status = @status,
  source = sqlc.narg(source),
  notes = sqlc.narg(notes)
where id = @id::uuid and user_id = @user_id::uuid and deleted_at is null
  and exists (select 1 from people p where p.id = @person_id and p.user_id = @user_id and p.deleted_at is null);

-- name: SoftDeleteCommitment :execrows
update commitments set deleted_at = now() where id = @id and user_id = @user_id and deleted_at is null;

-- name: RestoreCommitment :execrows
update commitments c set deleted_at = null where c.id = @id and c.user_id = @user_id and c.deleted_at is not null
  and exists (select 1 from people p where p.id = c.person_id and p.deleted_at is null);
