package bookings

import (
	"errors"
	"net/http"
	"time"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/auth"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/httpapi"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return
	}

	var in CreateBookingInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "Invalid request body")
		return
	}

	idempotencyKey := r.Header.Get("Idempotency-Key")
	created, replayed, err := h.service.Create(r.Context(), user, in, idempotencyKey)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		case errors.Is(err, ErrResourceNotFound):
			httpapi.WriteError(w, r, http.StatusNotFound, "RESOURCE_NOT_FOUND", "Resource not found")
		case errors.Is(err, ErrResourceInactive):
			httpapi.WriteError(w, r, http.StatusConflict, "RESOURCE_INACTIVE", "Resource is currently inactive")
		case errors.Is(err, ErrOutsideAvailability):
			httpapi.WriteError(w, r, http.StatusConflict, "OUTSIDE_AVAILABILITY", "Requested interval falls outside the resource availability schedule")
		case errors.Is(err, ErrBookingConflict):
			httpapi.WriteError(w, r, http.StatusConflict, "BOOKING_CONFLICT", "Requested time slot overlaps an existing active reservation")
		case errors.Is(err, ErrIdempotencyConflict):
			httpapi.WriteError(w, r, http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency-Key was already used with a different booking payload")
		default:
			httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create booking")
		}
		return
	}

	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	httpapi.WriteJSON(w, status, created)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return
	}

	q := r.URL.Query()
	page, limit := httpapi.ParsePagination(r)

	filter := ListFilter{
		ResourceID: q.Get("resourceId"),
		Status:     q.Get("status"),
	}
	if user.Role != "admin" || q.Get("mine") == "true" {
		filter.UserID = user.ID
	}

	if rawFrom := q.Get("from"); rawFrom != "" {
		t, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid 'from' RFC3339 timestamp")
			return
		}
		utc := t.UTC()
		filter.From = &utc
	}
	if rawTo := q.Get("to"); rawTo != "" {
		t, err := time.Parse(time.RFC3339, rawTo)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid 'to' RFC3339 timestamp")
			return
		}
		utc := t.UTC()
		filter.To = &utc
	}

	items, total, err := h.service.List(r.Context(), filter, page, limit)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list bookings")
		return
	}

	httpapi.WriteJSONWithMeta(w, http.StatusOK, items, httpapi.BuildPaginationMeta(page, limit, total))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return
	}

	id := r.PathValue("id")
	detail, err := h.service.GetByID(r.Context(), user, id)
	if err != nil {
		switch {
		case errors.Is(err, ErrBookingNotFound):
			httpapi.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Booking not found")
		case errors.Is(err, ErrForbidden):
			httpapi.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have access to this booking")
		default:
			httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load booking")
		}
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, detail)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return
	}

	id := r.PathValue("id")
	updated, err := h.service.Cancel(r.Context(), user, id)
	if err != nil {
		switch {
		case errors.Is(err, ErrBookingNotFound):
			httpapi.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Booking not found")
		case errors.Is(err, ErrForbidden):
			httpapi.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "You do not have permission to cancel this booking")
		case errors.Is(err, ErrAlreadyCancelled):
			httpapi.WriteError(w, r, http.StatusConflict, "ALREADY_CANCELLED", "Booking is already cancelled")
		default:
			httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to cancel booking")
		}
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, updated)
}

func (h *Handler) DashboardSummary(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return
	}

	summary, err := h.service.DashboardSummary(r.Context(), user)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to compute dashboard summary")
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, summary)
}
