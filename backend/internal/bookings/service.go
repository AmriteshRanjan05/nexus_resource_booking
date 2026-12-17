package bookings

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/auth"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

var (
	ErrInvalidInput        = errors.New("invalid booking input")
	ErrResourceNotFound    = errors.New("resource not found")
	ErrResourceInactive    = errors.New("resource is inactive")
	ErrOutsideAvailability = errors.New("requested time is outside resource availability")
	ErrBookingConflict     = errors.New("requested time overlaps an existing active reservation")
	ErrIdempotencyConflict = errors.New("idempotency key already used with different request parameters")
	ErrBookingNotFound     = errors.New("booking not found")
	ErrForbidden           = errors.New("forbidden")
	ErrAlreadyCancelled    = errors.New("booking is already cancelled")
)

type Service struct {
	db              *sql.DB
	afterInsertHook func(ctx context.Context, tx *sql.Tx) error
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func computeRequestHash(resourceID string, startUTC, endUTC time.Time, title string) string {
	raw := fmt.Sprintf("%s|%s|%s|%s", resourceID, startUTC.Format(time.RFC3339Nano), endUTC.Format(time.RFC3339Nano), title)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func isDeadlockError(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1213
}

func (s *Service) Create(ctx context.Context, actor auth.AuthUser, in CreateBookingInput, idempotencyKey string) (Booking, bool, error) {
	in.ResourceID = strings.TrimSpace(in.ResourceID)
	in.Title = strings.TrimSpace(in.Title)
	in.Notes = strings.TrimSpace(in.Notes)
	idempotencyKey = strings.TrimSpace(idempotencyKey)

	if in.ResourceID == "" || len(in.Title) < 2 || len(in.Title) > 200 || len(idempotencyKey) > 128 {
		return Booking{}, false, fmt.Errorf("%w: valid resourceId and title (2..200 chars) required", ErrInvalidInput)
	}

	startParsed, err := time.Parse(time.RFC3339, in.StartAt)
	if err != nil {
		return Booking{}, false, fmt.Errorf("%w: startAt must be RFC3339", ErrInvalidInput)
	}
	endParsed, err := time.Parse(time.RFC3339, in.EndAt)
	if err != nil {
		return Booking{}, false, fmt.Errorf("%w: endAt must be RFC3339", ErrInvalidInput)
	}

	startUTC := startParsed.UTC()
	endUTC := endParsed.UTC()
	if !startUTC.Before(endUTC) {
		return Booking{}, false, fmt.Errorf("%w: startAt must be strictly before endAt", ErrInvalidInput)
	}

	reqHash := computeRequestHash(in.ResourceID, startUTC, endUTC, in.Title)

	var created Booking
	var replayed bool

	for attempt := 0; attempt < 3; attempt++ {
		created, replayed, err = s.createOnce(ctx, actor, in, startUTC, endUTC, idempotencyKey, reqHash)
		if err == nil {
			return created, replayed, nil
		}
		if !isDeadlockError(err) {
			return Booking{}, false, err
		}
	}

	return Booking{}, false, err
}

func (s *Service) createOnce(
	ctx context.Context,
	actor auth.AuthUser,
	in CreateBookingInput,
	startUTC, endUTC time.Time,
	idempotencyKey, reqHash string,
) (Booking, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return Booking{}, false, err
	}
	defer tx.Rollback()

	// Step 1: Lock target resource row exclusively so concurrent writes on this resource serialize.
	var resourceName, timezone string
	var isActive bool
	err = tx.QueryRowContext(ctx,
		`SELECT name, timezone, is_active FROM resources WHERE id = ? FOR UPDATE`,
		in.ResourceID,
	).Scan(&resourceName, &timezone, &isActive)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Booking{}, false, ErrResourceNotFound
		}
		return Booking{}, false, err
	}

	// Step 2: Check idempotency key inside the transaction.
	if idempotencyKey != "" {
		existing, found, err := s.findByIdempotencyKeyTx(ctx, tx, actor.ID, idempotencyKey)
		if err != nil {
			return Booking{}, false, err
		}
		if found {
			if existing.requestHash != reqHash {
				return Booking{}, false, ErrIdempotencyConflict
			}
			existing.booking.ResourceName = resourceName
			existing.booking.UserName = actor.Name
			return existing.booking, true, nil
		}
	}

	// Step 3: Validate resource active status.
	if !isActive {
		return Booking{}, false, ErrResourceInactive
	}

	// Step 4: Validate requested [startUTC, endUTC) fits configured availability windows.
	windows, err := loadAvailabilityWindowsTx(ctx, tx, in.ResourceID)
	if err != nil {
		return Booking{}, false, err
	}
	if !FitsAvailabilityWindows(startUTC, endUTC, timezone, windows) {
		return Booking{}, false, ErrOutsideAvailability
	}

	// Step 5: Check overlap against active (pending/confirmed) bookings inside the locked transaction.
	var conflictID string
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM bookings
		 WHERE resource_id = ?
		   AND status IN ('pending', 'confirmed')
		   AND start_at < ?
		   AND end_at > ?
		 LIMIT 1`,
		in.ResourceID, endUTC, startUTC,
	).Scan(&conflictID)
	if err == nil {
		return Booking{}, false, ErrBookingConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Booking{}, false, err
	}

	// Step 6: Insert confirmed booking + audit event atomically.
	now := time.Now().UTC()
	bookingID := uuid.NewString()

	var idempPtr, hashPtr any
	if idempotencyKey != "" {
		idempPtr = idempotencyKey
		hashPtr = reqHash
	}

	_, err = tx.ExecContext(ctx,
		`INSERT INTO bookings (id, resource_id, user_id, title, notes, start_at, end_at, status, idempotency_key, request_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 'confirmed', ?, ?, ?, ?)`,
		bookingID, in.ResourceID, actor.ID, in.Title, in.Notes, startUTC, endUTC, idempPtr, hashPtr, now, now,
	)
	if err != nil {
		return Booking{}, false, err
	}

	detailsJSON, _ := json.Marshal(map[string]any{
		"resourceId": in.ResourceID,
		"startAt":    startUTC.Format(time.RFC3339),
		"endAt":      endUTC.Format(time.RFC3339),
		"title":      in.Title,
	})
	_, err = tx.ExecContext(ctx,
		`INSERT INTO booking_audit_logs (id, booking_id, actor_id, action, details, created_at)
		 VALUES (?, ?, ?, 'CONFIRMED', ?, ?)`,
		uuid.NewString(), bookingID, actor.ID, string(detailsJSON), now,
	)
	if err != nil {
		return Booking{}, false, err
	}

	if s.afterInsertHook != nil {
		if err := s.afterInsertHook(ctx, tx); err != nil {
			return Booking{}, false, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Booking{}, false, err
	}

	return Booking{
		ID:             bookingID,
		ResourceID:     in.ResourceID,
		ResourceName:   resourceName,
		UserID:         actor.ID,
		UserName:       actor.Name,
		Title:          in.Title,
		Notes:          in.Notes,
		StartAt:        startUTC,
		EndAt:          endUTC,
		Status:         "confirmed",
		IdempotencyKey: idempotencyKey,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, false, nil
}

type idempotentRow struct {
	booking     Booking
	requestHash string
}

func (s *Service) findByIdempotencyKeyTx(ctx context.Context, tx *sql.Tx, userID, key string) (idempotentRow, bool, error) {
	var row idempotentRow
	var notes, hash sql.NullString
	var cancelledAt sql.NullTime
	var cancelledBy sql.NullString

	err := tx.QueryRowContext(ctx,
		`SELECT id, resource_id, user_id, title, notes, start_at, end_at, status, request_hash, cancelled_at, cancelled_by, created_at, updated_at
		 FROM bookings
		 WHERE user_id = ? AND idempotency_key = ?`,
		userID, key,
	).Scan(
		&row.booking.ID,
		&row.booking.ResourceID,
		&row.booking.UserID,
		&row.booking.Title,
		&notes,
		&row.booking.StartAt,
		&row.booking.EndAt,
		&row.booking.Status,
		&hash,
		&cancelledAt,
		&cancelledBy,
		&row.booking.CreatedAt,
		&row.booking.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return idempotentRow{}, false, nil
		}
		return idempotentRow{}, false, err
	}

	row.booking.Notes = notes.String
	row.booking.IdempotencyKey = key
	row.booking.StartAt = row.booking.StartAt.UTC()
	row.booking.EndAt = row.booking.EndAt.UTC()
	row.requestHash = hash.String
	if cancelledAt.Valid {
		t := cancelledAt.Time.UTC()
		row.booking.CancelledAt = &t
	}
	if cancelledBy.Valid {
		row.booking.CancelledBy = cancelledBy.String
	}
	return row, true, nil
}

func loadAvailabilityWindowsTx(ctx context.Context, tx *sql.Tx, resourceID string) ([]AvailabilityWindow, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT day_of_week, start_minute, end_minute
		 FROM resource_availability_windows
		 WHERE resource_id = ?`,
		resourceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var windows []AvailabilityWindow
	for rows.Next() {
		var w AvailabilityWindow
		if err := rows.Scan(&w.DayOfWeek, &w.StartMinute, &w.EndMinute); err != nil {
			return nil, err
		}
		windows = append(windows, w)
	}
	return windows, rows.Err()
}

func (s *Service) Cancel(ctx context.Context, actor auth.AuthUser, bookingID string) (Booking, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return Booking{}, err
	}
	defer tx.Rollback()

	var resourceID, ownerID, status string
	err = tx.QueryRowContext(ctx,
		`SELECT resource_id, user_id, status FROM bookings WHERE id = ?`,
		bookingID,
	).Scan(&resourceID, &ownerID, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Booking{}, ErrBookingNotFound
		}
		return Booking{}, err
	}

	if ownerID != actor.ID && actor.Role != "admin" {
		return Booking{}, ErrForbidden
	}

	// Lock parent resource row in the same lock order as Create to prevent deadlocks.
	var lockID string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM resources WHERE id = ? FOR UPDATE`, resourceID).Scan(&lockID); err != nil {
		return Booking{}, err
	}

	err = tx.QueryRowContext(ctx, `SELECT status FROM bookings WHERE id = ? FOR UPDATE`, bookingID).Scan(&status)
	if err != nil {
		return Booking{}, err
	}
	if status == "cancelled" {
		return Booking{}, ErrAlreadyCancelled
	}

	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx,
		`UPDATE bookings SET status = 'cancelled', cancelled_at = ?, cancelled_by = ?, updated_at = ? WHERE id = ?`,
		now, actor.ID, now, bookingID,
	)
	if err != nil {
		return Booking{}, err
	}

	detailsJSON, _ := json.Marshal(map[string]any{
		"cancelledBy": actor.ID,
		"role":        actor.Role,
	})
	_, err = tx.ExecContext(ctx,
		`INSERT INTO booking_audit_logs (id, booking_id, actor_id, action, details, created_at)
		 VALUES (?, ?, ?, 'CANCELLED', ?, ?)`,
		uuid.NewString(), bookingID, actor.ID, string(detailsJSON), now,
	)
	if err != nil {
		return Booking{}, err
	}

	if err := tx.Commit(); err != nil {
		return Booking{}, err
	}

	detail, err := s.GetByID(ctx, actor, bookingID)
	if err != nil {
		return Booking{}, err
	}
	return detail.Booking, nil
}

func (s *Service) GetByID(ctx context.Context, actor auth.AuthUser, bookingID string) (BookingDetail, error) {
	var b Booking
	var notes, idemp, cancelledBy sql.NullString
	var cancelledAt sql.NullTime

	err := s.db.QueryRowContext(ctx,
		`SELECT b.id, b.resource_id, r.name, b.user_id, u.name, b.title, b.notes,
		        b.start_at, b.end_at, b.status, b.idempotency_key, b.cancelled_at, b.cancelled_by, b.created_at, b.updated_at
		 FROM bookings b
		 JOIN resources r ON r.id = b.resource_id
		 JOIN users u ON u.id = b.user_id
		 WHERE b.id = ?`,
		bookingID,
	).Scan(
		&b.ID, &b.ResourceID, &b.ResourceName, &b.UserID, &b.UserName,
		&b.Title, &notes, &b.StartAt, &b.EndAt, &b.Status,
		&idemp, &cancelledAt, &cancelledBy, &b.CreatedAt, &b.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return BookingDetail{}, ErrBookingNotFound
		}
		return BookingDetail{}, err
	}

	if b.UserID != actor.ID && actor.Role != "admin" {
		return BookingDetail{}, ErrForbidden
	}

	b.Notes = notes.String
	b.IdempotencyKey = idemp.String
	b.StartAt = b.StartAt.UTC()
	b.EndAt = b.EndAt.UTC()
	if cancelledAt.Valid {
		t := cancelledAt.Time.UTC()
		b.CancelledAt = &t
	}
	if cancelledBy.Valid {
		b.CancelledBy = cancelledBy.String
	}

	rows, err := s.db.QueryContext(ctx,
		`SELECT a.id, a.booking_id, a.actor_id, u.name, a.action, CAST(a.details AS CHAR), a.created_at
		 FROM booking_audit_logs a
		 JOIN users u ON u.id = a.actor_id
		 WHERE a.booking_id = ?
		 ORDER BY a.created_at ASC`,
		bookingID,
	)
	if err != nil {
		return BookingDetail{}, err
	}
	defer rows.Close()

	logs := make([]AuditLogEntry, 0)
	for rows.Next() {
		var entry AuditLogEntry
		if err := rows.Scan(&entry.ID, &entry.BookingID, &entry.ActorID, &entry.ActorName, &entry.Action, &entry.Details, &entry.CreatedAt); err != nil {
			return BookingDetail{}, err
		}
		logs = append(logs, entry)
	}
	if err := rows.Err(); err != nil {
		return BookingDetail{}, err
	}

	return BookingDetail{Booking: b, AuditLogs: logs}, nil
}

func (s *Service) List(ctx context.Context, f ListFilter, page, limit int) ([]Booking, int, error) {
	var clauses []string
	var args []any

	if f.UserID != "" {
		clauses = append(clauses, "b.user_id = ?")
		args = append(args, f.UserID)
	}
	if f.ResourceID != "" {
		clauses = append(clauses, "b.resource_id = ?")
		args = append(args, f.ResourceID)
	}
	if f.Status != "" {
		clauses = append(clauses, "b.status = ?")
		args = append(args, f.Status)
	}
	if f.From != nil {
		clauses = append(clauses, "b.end_at > ?")
		args = append(args, f.From.UTC())
	}
	if f.To != nil {
		clauses = append(clauses, "b.start_at < ?")
		args = append(args, f.To.UTC())
	}

	whereSQL := ""
	if len(clauses) > 0 {
		whereSQL = "WHERE " + strings.Join(clauses, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM bookings b "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * limit
	query := fmt.Sprintf(
		`SELECT b.id, b.resource_id, r.name, b.user_id, u.name, b.title, b.notes,
		        b.start_at, b.end_at, b.status, b.cancelled_at, b.created_at, b.updated_at
		 FROM bookings b
		 JOIN resources r ON r.id = b.resource_id
		 JOIN users u ON u.id = b.user_id
		 %s
		 ORDER BY b.start_at DESC
		 LIMIT ? OFFSET ?`,
		whereSQL,
	)
	listArgs := append(append([]any{}, args...), limit, offset)

	rows, err := s.db.QueryContext(ctx, query, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]Booking, 0)
	for rows.Next() {
		var b Booking
		var notes sql.NullString
		var cancelledAt sql.NullTime
		if err := rows.Scan(
			&b.ID, &b.ResourceID, &b.ResourceName, &b.UserID, &b.UserName,
			&b.Title, &notes, &b.StartAt, &b.EndAt, &b.Status, &cancelledAt,
			&b.CreatedAt, &b.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		b.Notes = notes.String
		b.StartAt = b.StartAt.UTC()
		b.EndAt = b.EndAt.UTC()
		if cancelledAt.Valid {
			t := cancelledAt.Time.UTC()
			b.CancelledAt = &t
		}
		items = append(items, b)
	}
	return items, total, rows.Err()
}

func (s *Service) DashboardSummary(ctx context.Context, actor auth.AuthUser) (DashboardSummary, error) {
	var sum DashboardSummary
	now := time.Now().UTC()

	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources`).Scan(&sum.TotalResources); err != nil {
		return DashboardSummary{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resources WHERE is_active = TRUE`).Scan(&sum.ActiveResources); err != nil {
		return DashboardSummary{}, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM bookings WHERE status IN ('pending', 'confirmed') AND end_at > ?`, now,
	).Scan(&sum.UpcomingConfirmedBookings); err != nil {
		return DashboardSummary{}, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM bookings WHERE user_id = ? AND status IN ('pending', 'confirmed') AND end_at > ?`, actor.ID, now,
	).Scan(&sum.MyUpcomingBookings); err != nil {
		return DashboardSummary{}, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM bookings WHERE status = 'cancelled'`,
	).Scan(&sum.CancelledBookings); err != nil {
		return DashboardSummary{}, err
	}

	filter := ListFilter{}
	if actor.Role != "admin" {
		filter.UserID = actor.ID
	}
	recent, _, err := s.List(ctx, filter, 1, 8)
	if err != nil {
		return DashboardSummary{}, err
	}
	sum.RecentBookings = recent
	return sum, nil
}
