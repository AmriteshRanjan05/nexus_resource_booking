package resources

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrInvalidInput = errors.New("invalid resource input")
)

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func validateWindows(windows []WindowInput) error {
	for _, w := range windows {
		if w.DayOfWeek < 0 || w.DayOfWeek > 6 {
			return fmt.Errorf("%w: dayOfWeek must be 0..6", ErrInvalidInput)
		}
		if w.StartMinute < 0 || w.EndMinute > 1440 || w.StartMinute >= w.EndMinute {
			return fmt.Errorf("%w: invalid startMinute/endMinute", ErrInvalidInput)
		}
	}
	return nil
}

func defaultWeekdayWindows() []WindowInput {
	out := make([]WindowInput, 0, 5)
	for d := 1; d <= 5; d++ {
		out = append(out, WindowInput{DayOfWeek: d, StartMinute: 8 * 60, EndMinute: 20 * 60})
	}
	return out
}

func (s *Service) Create(ctx context.Context, actorID string, in CreateResourceInput) (Resource, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Category = strings.TrimSpace(in.Category)
	in.Location = strings.TrimSpace(in.Location)
	if in.Capacity == 0 {
		in.Capacity = 1
	}
	if strings.TrimSpace(in.Timezone) == "" {
		in.Timezone = "UTC"
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		return Resource{}, fmt.Errorf("%w: invalid timezone", ErrInvalidInput)
	}
	if len(in.Name) < 2 || len(in.Category) < 2 || in.Capacity < 1 {
		return Resource{}, ErrInvalidInput
	}

	windows := in.Windows
	if len(windows) == 0 {
		windows = defaultWeekdayWindows()
	}
	if err := validateWindows(windows); err != nil {
		return Resource{}, err
	}

	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	now := time.Now().UTC()
	resID := uuid.NewString()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Resource{}, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO resources (id, name, category, description, location, capacity, timezone, is_active, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		resID, in.Name, in.Category, in.Description, in.Location, in.Capacity, in.Timezone, isActive, actorID, now, now,
	)
	if err != nil {
		return Resource{}, err
	}

	for _, w := range windows {
		_, err = tx.ExecContext(ctx,
			`INSERT INTO resource_availability_windows (id, resource_id, day_of_week, start_minute, end_minute)
			 VALUES (?, ?, ?, ?, ?)`,
			uuid.NewString(), resID, w.DayOfWeek, w.StartMinute, w.EndMinute,
		)
		if err != nil {
			return Resource{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Resource{}, err
	}

	return s.GetByID(ctx, resID)
}

func (s *Service) GetByID(ctx context.Context, id string) (Resource, error) {
	var r Resource
	var desc sql.NullString

	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, category, description, location, capacity, timezone, is_active, created_by, created_at, updated_at
		 FROM resources WHERE id = ?`,
		id,
	).Scan(&r.ID, &r.Name, &r.Category, &desc, &r.Location, &r.Capacity, &r.Timezone, &r.IsActive, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Resource{}, ErrNotFound
		}
		return Resource{}, err
	}
	r.Description = desc.String

	windows, err := s.loadWindows(ctx, r.ID)
	if err != nil {
		return Resource{}, err
	}
	r.AvailabilityWindows = windows
	return r, nil
}

// EscapeLikePattern escapes LIKE metacharacters using '!' as the explicit SQL ESCAPE character
// so user-entered '%', '_', and '!' match literally without SQL mode ambiguity.
func EscapeLikePattern(raw string) string {
	replacer := strings.NewReplacer(
		"!", "!!",
		"%", "!%",
		"_", "!_",
	)
	return replacer.Replace(strings.TrimSpace(raw))
}

func (s *Service) List(ctx context.Context, search, category string, activeOnly bool, page, limit int) ([]Resource, int, error) {
	var clauses []string
	var args []any

	if activeOnly {
		clauses = append(clauses, "is_active = TRUE")
	}
	if strings.TrimSpace(category) != "" {
		clauses = append(clauses, "category = ?")
		args = append(args, strings.TrimSpace(category))
	}
	if strings.TrimSpace(search) != "" {
		like := "%" + EscapeLikePattern(search) + "%"
		clauses = append(clauses, "(name LIKE ? ESCAPE '!' OR description LIKE ? ESCAPE '!' OR location LIKE ? ESCAPE '!')")
		args = append(args, like, like, like)
	}

	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = "WHERE " + strings.Join(clauses, " AND ")
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM resources " + whereSQL
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	listQuery := fmt.Sprintf(
		`SELECT id, name, category, description, location, capacity, timezone, is_active, created_by, created_at, updated_at
		 FROM resources %s ORDER BY is_active DESC, name ASC LIMIT ? OFFSET ?`,
		whereSQL,
	)
	listArgs := append(append([]any{}, args...), limit, offset)

	rows, err := s.db.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]Resource, 0)
	for rows.Next() {
		var r Resource
		var desc sql.NullString
		if err := rows.Scan(&r.ID, &r.Name, &r.Category, &desc, &r.Location, &r.Capacity, &r.Timezone, &r.IsActive, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, 0, err
		}
		r.Description = desc.String
		items = append(items, r)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	for i := range items {
		windows, err := s.loadWindows(ctx, items[i].ID)
		if err != nil {
			return nil, 0, err
		}
		items[i].AvailabilityWindows = windows
	}

	return items, total, nil
}

func (s *Service) Update(ctx context.Context, id string, in UpdateResourceInput) (Resource, error) {
	current, err := s.GetByID(ctx, id)
	if err != nil {
		return Resource{}, err
	}

	name := current.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if len(name) < 2 {
			return Resource{}, ErrInvalidInput
		}
	}
	category := current.Category
	if in.Category != nil {
		category = strings.TrimSpace(*in.Category)
		if len(category) < 2 {
			return Resource{}, ErrInvalidInput
		}
	}
	description := current.Description
	if in.Description != nil {
		description = *in.Description
	}
	location := current.Location
	if in.Location != nil {
		location = strings.TrimSpace(*in.Location)
	}
	capacity := current.Capacity
	if in.Capacity != nil {
		capacity = *in.Capacity
		if capacity < 1 {
			return Resource{}, ErrInvalidInput
		}
	}
	tz := current.Timezone
	if in.Timezone != nil {
		tz = strings.TrimSpace(*in.Timezone)
		if _, err := time.LoadLocation(tz); err != nil {
			return Resource{}, fmt.Errorf("%w: invalid timezone", ErrInvalidInput)
		}
	}
	isActive := current.IsActive
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	if in.Windows != nil {
		if len(in.Windows) == 0 {
			return Resource{}, fmt.Errorf("%w: availabilityWindows cannot be empty when supplied", ErrInvalidInput)
		}
		if err := validateWindows(in.Windows); err != nil {
			return Resource{}, err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Resource{}, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx,
		`UPDATE resources
		 SET name = ?, category = ?, description = ?, location = ?, capacity = ?, timezone = ?, is_active = ?, updated_at = ?
		 WHERE id = ?`,
		name, category, description, location, capacity, tz, isActive, time.Now().UTC(), id,
	)
	if err != nil {
		return Resource{}, err
	}

	if in.Windows != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_availability_windows WHERE resource_id = ?`, id); err != nil {
			return Resource{}, err
		}
		for _, w := range in.Windows {
			_, err = tx.ExecContext(ctx,
				`INSERT INTO resource_availability_windows (id, resource_id, day_of_week, start_minute, end_minute)
				 VALUES (?, ?, ?, ?, ?)`,
				uuid.NewString(), id, w.DayOfWeek, w.StartMinute, w.EndMinute,
			)
			if err != nil {
				return Resource{}, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return Resource{}, err
	}

	return s.GetByID(ctx, id)
}

func (s *Service) GetAvailability(ctx context.Context, resourceID string, from, to time.Time) (Resource, []BookedSlot, error) {
	if !from.Before(to) {
		return Resource{}, nil, fmt.Errorf("%w: from must be before to", ErrInvalidInput)
	}

	res, err := s.GetByID(ctx, resourceID)
	if err != nil {
		return Resource{}, nil, err
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT id, start_at, end_at, status
		 FROM bookings
		 WHERE resource_id = ?
		   AND status IN ('pending', 'confirmed')
		   AND start_at < ?
		   AND end_at > ?
		 ORDER BY start_at ASC`,
		resourceID, to.UTC(), from.UTC(),
	)
	if err != nil {
		return Resource{}, nil, err
	}
	defer rows.Close()

	slots := make([]BookedSlot, 0)
	for rows.Next() {
		var slot BookedSlot
		if err := rows.Scan(&slot.ID, &slot.StartAt, &slot.EndAt, &slot.Status); err != nil {
			return Resource{}, nil, err
		}
		slot.StartAt = slot.StartAt.UTC()
		slot.EndAt = slot.EndAt.UTC()
		slots = append(slots, slot)
	}
	if err := rows.Err(); err != nil {
		return Resource{}, nil, err
	}

	return res, slots, nil
}

func (s *Service) loadWindows(ctx context.Context, resourceID string) ([]AvailabilityWindow, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, resource_id, day_of_week, start_minute, end_minute
		 FROM resource_availability_windows
		 WHERE resource_id = ?
		 ORDER BY day_of_week ASC, start_minute ASC`,
		resourceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	windows := make([]AvailabilityWindow, 0)
	for rows.Next() {
		var w AvailabilityWindow
		if err := rows.Scan(&w.ID, &w.ResourceID, &w.DayOfWeek, &w.StartMinute, &w.EndMinute); err != nil {
			return nil, err
		}
		windows = append(windows, w)
	}
	return windows, rows.Err()
}
