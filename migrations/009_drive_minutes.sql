-- +goose Up
-- One existing tenth is exactly six minutes. Keep the whole tenths readable
-- by the previous release and store only the remainder (0..5) alongside them.
alter table app_profile
  add column total_extra_minutes smallint not null default 0 check (total_extra_minutes between 0 and 5),
  add column night_extra_minutes smallint not null default 0 check (night_extra_minutes between 0 and 5),
  add constraint profile_minute_bounds check (
    total_hours * 60 + total_extra_minutes <= 60000 and
    night_hours * 60 + night_extra_minutes <= total_hours * 60 + total_extra_minutes
  ) not valid;

alter table hour_entries
  add column total_extra_minutes smallint not null default 0 check (total_extra_minutes between 0 and 5),
  add column night_extra_minutes smallint not null default 0 check (night_extra_minutes between 0 and 5),
  add constraint journal_minute_bounds check (
    total_tenths * 6 + total_extra_minutes <= 60000 and
    night_tenths * 6 + night_extra_minutes <= 60000 and
    (recorded_on is null or night_tenths * 6 + night_extra_minutes <= total_tenths * 6 + total_extra_minutes)
  );

-- During a rolling update the previous writer inserts a snapshot under the
-- profile lock before updating the tenths. Carry its untouched remainder
-- into that snapshot too, so replay cannot shift minutes between weeks.
alter table hour_entries
  alter column total_extra_minutes drop default,
  alter column night_extra_minutes drop default;

-- +goose StatementBegin
create function carry_drive_minutes() returns trigger language plpgsql as $$
begin
  select total_extra_minutes, night_extra_minutes
    into new.total_extra_minutes, new.night_extra_minutes
    from app_profile where driver_id = new.driver_id;
  return new;
end;
$$;
-- +goose StatementEnd
create trigger carry_drive_minutes before insert on hour_entries
  for each row when (new.total_extra_minutes is null and new.night_extra_minutes is null)
  execute function carry_drive_minutes();

-- +goose Down
-- Roll back the binary without reverting this migration once minutes exist.
-- +goose StatementBegin
do $$
begin
  lock table app_profile, hour_entries in access exclusive mode;
  if exists (select 1 from app_profile where total_extra_minutes <> 0 or night_extra_minutes <> 0)
     or exists (select 1 from hour_entries where total_extra_minutes <> 0 or night_extra_minutes <> 0) then
    raise exception 'Cannot remove minute precision while recorded minutes would be lost';
  end if;
end;
$$;
-- +goose StatementEnd
drop trigger carry_drive_minutes on hour_entries;
drop function carry_drive_minutes();
alter table hour_entries drop column total_extra_minutes, drop column night_extra_minutes;
alter table app_profile drop column total_extra_minutes, drop column night_extra_minutes;
