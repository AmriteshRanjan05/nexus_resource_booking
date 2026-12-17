package bookings

import "time"

type Booking struct {
	ID             string     `json:"id"`
	ResourceID     string     `json:"resourceId"`
	ResourceName   string     `json:"resourceName,omitempty"`
	UserID         string     `json:"userId"`
	UserName       string     `json:"userName,omitempty"`
	Title          string     `json:"title"`
	Notes          string     `json:"notes"`
	StartAt        time.Time  `json:"startAt"`
	EndAt          time.Time  `json:"endAt"`
	Status         string     `json:"status"`
	IdempotencyKey string     `json:"idempotencyKey,omitempty"`
	CancelledAt    *time.Time `json:"cancelledAt,omitempty"`
	CancelledBy    string     `json:"cancelledBy,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

type AuditLogEntry struct {
	ID        string    `json:"id"`
	BookingID string    `json:"bookingId"`
	ActorID   string    `json:"actorId"`
	ActorName string    `json:"actorName,omitempty"`
	Action    string    `json:"action"`
	Details   string    `json:"details"`
	CreatedAt time.Time `json:"createdAt"`
}

type BookingDetail struct {
	Booking
	AuditLogs []AuditLogEntry `json:"auditLogs"`
}

type CreateBookingInput struct {
	ResourceID string `json:"resourceId"`
	Title      string `json:"title"`
	Notes      string `json:"notes"`
	StartAt    string `json:"startAt"`
	EndAt      string `json:"endAt"`
}

type ListFilter struct {
	UserID     string
	ResourceID string
	Status     string
	From       *time.Time
	To         *time.Time
}

type DashboardSummary struct {
	TotalResources            int       `json:"totalResources"`
	ActiveResources           int       `json:"activeResources"`
	UpcomingConfirmedBookings int       `json:"upcomingConfirmedBookings"`
	MyUpcomingBookings        int       `json:"myUpcomingBookings"`
	CancelledBookings         int       `json:"cancelledBookings"`
	RecentBookings            []Booking `json:"recentBookings"`
}
