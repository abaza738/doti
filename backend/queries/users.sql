-- name: GetUser :one
select * from users where id = $1 and deleted_at is null;

-- name: GetUserByEmail :one
select * from users where lower(email) = lower(@email::text) and deleted_at is null;

-- name: CreateUser :one
insert into users (email, display_name, avatar_url, time_zone)
values (@email, @display_name, @avatar_url, @time_zone)
returning *;

-- name: UpdateUserFromProvider :exec
update users set
  display_name = coalesce(display_name, sqlc.narg(display_name)),
  avatar_url = coalesce(sqlc.narg(avatar_url), avatar_url)
where id = @id;

-- name: UpdateUser :one
update users set
  display_name = @display_name,
  time_zone = @time_zone,
  week_start = @week_start,
  review_day = @review_day,
  theme = @theme,
  review_reminder_enabled = @review_reminder_enabled,
  review_reminder_time = @review_reminder_time,
  digest_enabled = @digest_enabled,
  digest_time = @digest_time
where id = @id and deleted_at is null
returning *;

-- name: DeleteUser :exec
delete from users where id = $1;

-- name: ListReminderUsers :many
select * from users where deleted_at is null and (review_reminder_enabled or digest_enabled);

-- name: DisableReminder :exec
update users set
  review_reminder_enabled = case when @kind::text = 'review' then false else review_reminder_enabled end,
  digest_enabled = case when @kind::text = 'digest' then false else digest_enabled end
where id = @id;

-- name: CreateSession :exec
insert into sessions (id, user_id, expires_at, user_agent, ip)
values (@id, @user_id, @expires_at, @user_agent, @ip);

-- name: GetSession :one
select * from sessions where id = $1 and expires_at > now();

-- name: TouchSession :exec
update sessions set last_seen_at = now(), expires_at = @expires_at where id = @id;

-- name: ListSessions :many
select * from sessions where user_id = $1 and expires_at > now() order by last_seen_at desc;

-- name: DeleteSession :execrows
delete from sessions where id = @id and user_id = @user_id;

-- name: DeleteUserSessions :exec
delete from sessions where user_id = $1;

-- name: PurgeExpiredSessions :exec
delete from sessions where expires_at < now();

-- name: GetIdentity :one
select * from auth_identities where provider = @provider and provider_user_id = @provider_user_id;

-- name: CreateIdentity :exec
insert into auth_identities (user_id, provider, provider_user_id, email)
values (@user_id, @provider, @provider_user_id, @email)
on conflict (provider, provider_user_id) do update set email = excluded.email;

-- name: ListIdentities :many
select * from auth_identities where user_id = $1 order by provider;

-- name: ClaimReminder :execrows
insert into reminder_log (user_id, kind, for_date) values (@user_id, @kind, @for_date)
on conflict do nothing;

-- name: UnclaimReminder :exec
delete from reminder_log where user_id = @user_id and kind = @kind and for_date = @for_date;
