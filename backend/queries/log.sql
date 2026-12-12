-- name: ListLogEntries :many
select le.id, le.date, le.text, le.tags, le.created_at, le.updated_at,
  coalesce((select array_agg(lep.person_id order by p.name)
            from log_entry_people lep join people p on p.id = lep.person_id and p.deleted_at is null
            where lep.log_entry_id = le.id), '{}')::uuid[] as person_ids,
  win.id as win_id,
  tk.id as task_id,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, now()), '-infinity', 'infinity'))
            from task_sessions s where s.task_id = tk.id and s.deleted_at is null), 0)::int as task_seconds
from log_entries le
left join wins win on win.log_entry_id = le.id and win.deleted_at is null
left join tasks tk on tk.log_entry_id = le.id and tk.deleted_at is null
where le.user_id = @user_id and le.deleted_at is null
  and (sqlc.narg(date_from)::date is null or le.date >= sqlc.narg(date_from))
  and (sqlc.narg(date_to)::date is null or le.date <= sqlc.narg(date_to))
  and (sqlc.narg(tag)::text is null or sqlc.narg(tag) = any(le.tags))
  and (sqlc.narg(person_id)::uuid is null or exists (
        select 1 from log_entry_people x where x.log_entry_id = le.id and x.person_id = sqlc.narg(person_id)))
order by le.date desc, le.created_at desc, le.id desc
limit @lim offset @off;

-- name: GetLogEntry :one
select le.id, le.date, le.text, le.tags, le.created_at, le.updated_at,
  coalesce((select array_agg(lep.person_id order by p.name)
            from log_entry_people lep join people p on p.id = lep.person_id and p.deleted_at is null
            where lep.log_entry_id = le.id), '{}')::uuid[] as person_ids,
  win.id as win_id,
  tk.id as task_id,
  coalesce((select sum(overlap_seconds(s.started_at, coalesce(s.ended_at, now()), '-infinity', 'infinity'))
            from task_sessions s where s.task_id = tk.id and s.deleted_at is null), 0)::int as task_seconds
from log_entries le
left join wins win on win.log_entry_id = le.id and win.deleted_at is null
left join tasks tk on tk.log_entry_id = le.id and tk.deleted_at is null
where le.id = @id and le.user_id = @user_id and le.deleted_at is null;

-- name: CreateLogEntry :one
insert into log_entries (user_id, date, text, tags) values (@user_id, @date, @text, @tags)
returning id;

-- name: UpdateLogEntry :execrows
update log_entries set date = @date, text = @text, tags = @tags
where id = @id and user_id = @user_id and deleted_at is null;

-- name: ClearLogEntryPeople :exec
delete from log_entry_people where log_entry_id = @log_entry_id;

-- name: AddLogEntryPeople :execrows
insert into log_entry_people (log_entry_id, person_id)
select @log_entry_id, p.id from people p
where p.id = any(@person_ids::uuid[]) and p.user_id = @user_id and p.deleted_at is null
on conflict do nothing;

-- name: SoftDeleteLogEntry :execrows
update log_entries set deleted_at = now() where id = @id and user_id = @user_id and deleted_at is null;

-- name: RestoreLogEntry :execrows
update log_entries set deleted_at = null where id = @id and user_id = @user_id and deleted_at is not null;

-- name: LogCountsByDay :many
select date, count(*)::int as count from log_entries
where user_id = @user_id and deleted_at is null and date between @date_from and @date_to
group by date order by date;

-- name: ListTags :many
select distinct t::text as tag from (
  select unnest(le.tags) as t from log_entries le where le.user_id = @user_id::uuid and le.deleted_at is null
  union
  select unnest(w.tags) from wins w where w.user_id = @user_id::uuid and w.deleted_at is null
) x order by 1;
