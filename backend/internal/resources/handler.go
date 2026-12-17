package resources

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

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, limit := httpapi.ParsePagination(r)
	activeOnly := q.Get("activeOnly") == "true"

	items, total, err := h.service.List(r.Context(), q.Get("search"), q.Get("category"), activeOnly, page, limit)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list resources")
		return
	}

	httpapi.WriteJSONWithMeta(w, http.StatusOK, items, httpapi.BuildPaginationMeta(page, limit, total))
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		return
	}

	var in CreateResourceInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "Invalid request body")
		return
	}

	created, err := h.service.Create(r.Context(), user.ID, in)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to create resource")
		return
	}

	httpapi.WriteJSON(w, http.StatusCreated, created)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpapi.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Resource not found")
			return
		}
		httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch resource")
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in UpdateResourceInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, http.StatusBadRequest, "INVALID_JSON", "Invalid request body")
		return
	}

	updated, err := h.service.Update(r.Context(), id, in)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpapi.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Resource not found")
		case errors.Is(err, ErrInvalidInput):
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		default:
			httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update resource")
		}
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, updated)
}

func (h *Handler) Availability(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	now := time.Now().UTC()
	from := now
	to := now.Add(7 * 24 * time.Hour)

	if rawFrom := r.URL.Query().Get("from"); rawFrom != "" {
		parsed, err := time.Parse(time.RFC3339, rawFrom)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid 'from' RFC3339 timestamp")
			return
		}
		from = parsed.UTC()
	}
	if rawTo := r.URL.Query().Get("to"); rawTo != "" {
		parsed, err := time.Parse(time.RFC3339, rawTo)
		if err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid 'to' RFC3339 timestamp")
			return
		}
		to = parsed.UTC()
	}

	res, slots, err := h.service.GetAvailability(r.Context(), id, from, to)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			httpapi.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", "Resource not found")
		case errors.Is(err, ErrInvalidInput):
			httpapi.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		default:
			httpapi.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to fetch availability")
		}
		return
	}

	httpapi.WriteJSON(w, http.StatusOK, map[string]any{
		"resource":    res,
		"from":        from.UTC().Format(time.RFC3339),
		"to":          to.UTC().Format(time.RFC3339),
		"bookedSlots": slots,
	})
}
