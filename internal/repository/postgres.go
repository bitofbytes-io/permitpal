package repository

import (
	"context"
	"errors"
	"time"

	"github.com/drywaters/permitpal/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	db *pgxpool.Pool
}

func NewPostgresStore(db *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{db: db}
}

// Pool returns the connection pool, for exporting its statistics.
func (s *PostgresStore) Pool() *pgxpool.Pool {
	return s.db
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.db.Ping(ctx)
}

func (s *PostgresStore) GetTracker(ctx context.Context, driverID int64) (model.Tracker, error) {
	return s.tracker(ctx, driverID, nil)
}

// Readers see one snapshot. Writers lock the same driver profile first, then
// read the journal and skills at READ COMMITTED to include the preceding save.
func (s *PostgresStore) tracker(ctx context.Context, driverID int64, edit func(pgx.Tx, *model.Tracker) error) (model.Tracker, error) {
	query := `
		select permit_issue_date, road_test_date,
			(total_hours * 60)::int + total_extra_minutes,
			(night_hours * 60)::int + night_extra_minutes, updated_at
		from app_profile where driver_id=$1`
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	if edit != nil {
		query += " for update"
		opts = pgx.TxOptions{IsoLevel: pgx.ReadCommitted}
	}
	var tracker model.Tracker
	err := pgx.BeginTxFunc(ctx, s.db, opts, func(tx pgx.Tx) error {
		p := &tracker.Profile
		var total, night int
		err := tx.QueryRow(ctx, query, driverID).Scan(&p.PermitIssueDate, &p.RoadTestDate, &total, &night, &p.UpdatedAt)
		if err != nil {
			return err
		}
		p.TotalHours, p.NightHours = model.Hours(total), model.Hours(night)
		p.HourEntries, err = readHourEntries(ctx, tx, driverID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			select key, title, description, status as rating, rated_on, notes, sort_order, updated_at
			from requirement_items where driver_id=$1 order by sort_order`, driverID)
		if err != nil {
			return err
		}
		tracker.Requirements, err = pgx.CollectRows(rows, pgx.RowToStructByName[model.Requirement])
		if err != nil {
			return err
		}
		if edit != nil {
			return edit(tx, &tracker)
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Tracker{}, ErrNotFound
	}
	if err != nil {
		return model.Tracker{}, err
	}
	return tracker, nil
}

func (s *PostgresStore) UpdateProfile(ctx context.Context, driverID int64, change model.ProfileChange, recordedAt time.Time) (ProfileSave, error) {
	if err := validateProfileHours(change); err != nil {
		return ProfileSave{}, err
	}
	var earned []model.Milestone
	tracker, err := s.tracker(ctx, driverID, func(tx pgx.Tx, t *model.Tracker) error {
		previous := t.Profile
		if !change.MatchesHours(previous) {
			return ErrHoursChanged
		}
		next := change.Apply(previous, recordedAt)
		if added := next.HourEntries[len(previous.HourEntries):]; len(added) > 0 {
			if err := insertHourEntries(ctx, tx, driverID, recordedAt, added); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `
			update app_profile
			set permit_issue_date=$2, total_hours=($3::int / 6) / 10.0, night_hours=($4::int / 6) / 10.0,
				total_extra_minutes=$3 % 6, night_extra_minutes=$4 % 6, updated_at=$5, road_test_date=$6
			where driver_id=$1`, driverID, next.PermitIssueDate, model.Minutes(next.TotalHours), model.Minutes(next.NightHours), recordedAt, next.RoadTestDate)
		if err != nil {
			return err
		}
		t.Profile = next
		earned = model.NewMilestones(previous, next)
		return nil
	})
	if err != nil {
		return ProfileSave{}, err
	}
	return ProfileSave{Tracker: tracker, Celebrations: earned}, nil
}

func insertHourEntries(ctx context.Context, tx pgx.Tx, driverID int64, recordedAt time.Time, added []model.HourEntry) error {
	dates := make([]*time.Time, len(added))
	totals, nights := make([]int, len(added)), make([]int, len(added))
	for i, entry := range added {
		if !entry.RecordedOn.IsZero() {
			dates[i] = &entry.RecordedOn
		}
		totals[i], nights[i] = entry.TotalMinutes, entry.NightMinutes
	}
	// Journal replay follows id order, so insert any reconciliation first.
	_, err := tx.Exec(ctx, `
			insert into hour_entries (driver_id, recorded_at, recorded_on, total_tenths, night_tenths, total_extra_minutes, night_extra_minutes)
			select $1, $2, recorded_on, total / 6, night / 6, total % 6, night % 6
			from unnest($3::date[], $4::int[], $5::int[]) with ordinality as e(recorded_on, total, night, seq)
			order by seq`, driverID, recordedAt, dates, totals, nights)
	return err
}

func (s *PostgresStore) UpdateRequirement(ctx context.Context, driverID int64, change model.RequirementChange) (model.Tracker, error) {
	return s.tracker(ctx, driverID, func(tx pgx.Tx, t *model.Tracker) error {
		for i, existing := range t.Requirements {
			if existing.Key != change.Key {
				continue
			}
			req := change.Apply(existing)
			err := tx.QueryRow(ctx, `
				update requirement_items
				set status=$2, rated_on=$3, notes=$4, updated_at=now()
				where key=$1 and driver_id=$5 returning updated_at`, req.Key, req.Rating, req.RatedOn, req.Notes, driverID).Scan(&req.UpdatedAt)
			if err != nil {
				return err
			}
			t.Requirements[i] = req
			return nil
		}
		return ErrNotFound
	})
}

func readHourEntries(ctx context.Context, tx pgx.Tx, driverID int64) ([]model.HourEntry, error) {
	rows, err := tx.Query(ctx, `select recorded_at, recorded_on, total_tenths * 6 + total_extra_minutes, night_tenths * 6 + night_extra_minutes from hour_entries where driver_id=$1 order by id`, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []model.HourEntry
	for rows.Next() {
		var entry model.HourEntry
		var date *time.Time
		if err = rows.Scan(&entry.RecordedAt, &date, &entry.TotalMinutes, &entry.NightMinutes); err != nil {
			return nil, err
		}
		if date != nil {
			entry.RecordedOn = *date
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

const driverByUsername = `select id,username,display_name,session_generation from drivers where username=$1`

func (s *PostgresStore) DriverByUsername(ctx context.Context, username string) (model.Driver, error) {
	var driver model.Driver
	err := s.db.QueryRow(ctx, driverByUsername, username).Scan(&driver.ID, &driver.Username, &driver.DisplayName, &driver.SessionGeneration)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Driver{}, ErrNotFound
	}
	return driver, err
}

func (s *PostgresStore) EndSessions(ctx context.Context, username string, generation int64) error {
	_, err := s.db.Exec(ctx, `update drivers set session_generation = session_generation + 1 where username = $1 and session_generation = $2`, username, generation)
	return err
}

func (s *PostgresStore) EnsureDriver(ctx context.Context, username string, now time.Time) (model.Driver, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return model.Driver{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit
	driver := model.NewDriver(username)
	err = tx.QueryRow(ctx, `insert into drivers (username,display_name,created_at) values ($1,$2,$3) on conflict (username) do nothing returning id,session_generation`, username, driver.DisplayName, now).Scan(&driver.ID, &driver.SessionGeneration)
	created := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return model.Driver{}, err
	}
	if !created {
		err = tx.QueryRow(ctx, driverByUsername, username).Scan(&driver.ID, &driver.Username, &driver.DisplayName, &driver.SessionGeneration)
		if err != nil {
			return model.Driver{}, err
		}
	}
	if _, err = tx.Exec(ctx, `insert into app_profile (driver_id,updated_at) values ($1,$2) on conflict (driver_id) do nothing`, driver.ID, now); err != nil {
		return model.Driver{}, err
	}
	// Existing drivers retain their exact checklist, including Caleb's 13 legacy items.
	if created {
		var batch pgx.Batch
		for _, req := range model.DefaultRequirements(now) {
			batch.Queue(`
				insert into requirement_items (driver_id,key,title,description,status,sort_order,updated_at)
				values ($1,$2,$3,$4,$5,$6,$7)`, driver.ID, req.Key, req.Title, req.Description, req.Rating, req.SortOrder, now)
		}
		if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
			return model.Driver{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return model.Driver{}, err
	}
	return driver, nil
}
