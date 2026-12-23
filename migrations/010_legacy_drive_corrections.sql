-- +goose Up
-- The previous binary locks a profile, inserts a journal snapshot in tenths,
-- then updates the profile's tenths. Both writes must reconcile the same
-- hidden minutes against the same pre-save profile. Never rewrite history.
-- +goose StatementBegin
create or replace function carry_drive_minutes() returns trigger language plpgsql as $$
declare
  prior app_profile%rowtype;
  total integer;
  night integer;
begin
  if tg_op = 'INSERT' then
    select * into strict prior from app_profile where driver_id = new.driver_id;
    total := new.total_tenths;
    night := new.night_tenths;
  else
    prior := old;
    total := new.total_hours * 10;
    night := new.night_hours * 10;
  end if;

  new.total_extra_minutes := prior.total_extra_minutes;
  new.night_extra_minutes := prior.night_extra_minutes;
  if total = 10000 then
    new.total_extra_minutes := 0;
  end if;
  if night = 10000 then
    new.night_extra_minutes := 0;
  end if;

  -- If carried minutes would put night above total, preserve the value
  -- the driver left alone. If both changed, keep the total authoritative.
  if night = total and new.night_extra_minutes > new.total_extra_minutes then
    if night = prior.night_hours * 10 then
      new.total_extra_minutes := new.night_extra_minutes;
    else
      new.night_extra_minutes := new.total_extra_minutes;
    end if;
  end if;
  return new;
end;
$$;
-- +goose StatementEnd

-- 009 already limits the journal trigger to inserts omitting both remainders.
-- On profiles only intervene when untouched remainders would break a bound.
create trigger carry_drive_minutes before update of total_hours, night_hours on app_profile
  for each row when (
    new.total_extra_minutes = old.total_extra_minutes and
    new.night_extra_minutes = old.night_extra_minutes and
    (new.total_hours <> old.total_hours or new.night_hours <> old.night_hours) and
    ((new.total_hours = 1000 and new.total_extra_minutes > 0) or
     (new.night_hours = new.total_hours and new.night_extra_minutes > new.total_extra_minutes))
  ) execute function carry_drive_minutes();

-- +goose Down
drop trigger carry_drive_minutes on app_profile;
-- +goose StatementBegin
create or replace function carry_drive_minutes() returns trigger language plpgsql as $$
begin
  select total_extra_minutes, night_extra_minutes
    into new.total_extra_minutes, new.night_extra_minutes
    from app_profile where driver_id = new.driver_id;
  return new;
end;
$$;
-- +goose StatementEnd
