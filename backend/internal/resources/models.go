package resources

import "time"

type AvailabilityWindow struct {
	ID          string `json:"id"`
	ResourceID  string `json:"resourceId"`
	DayOfWeek   int    `json:"dayOfWeek"`
	StartMinute int    `json:"startMinute"`
	EndMinute   int    `json:"endMinute"`
}

type Resource struct {
	ID                  string               `json:"id"`
	Name                string               `json:"name"`
	Category            string               `json:"category"`
	Description         string               `json:"description"`
	Location            string               `json:"location"`
	Capacity            int                  `json:"capacity"`
	Timezone            string               `json:"timezone"`
	IsActive            bool                 `json:"isActive"`
	CreatedBy           string               `json:"createdBy"`
	CreatedAt           time.Time            `json:"createdAt"`
	UpdatedAt           time.Time            `json:"updatedAt"`
	AvailabilityWindows []AvailabilityWindow `json:"availabilityWindows"`
}

type BookedSlot struct {
	ID      string    `json:"id"`
	StartAt time.Time `json:"startAt"`
	EndAt   time.Time `json:"endAt"`
	Status  string    `json:"status"`
}

type WindowInput struct {
	DayOfWeek   int `json:"dayOfWeek"`
	StartMinute int `json:"startMinute"`
	EndMinute   int `json:"endMinute"`
}

type CreateResourceInput struct {
	Name        string        `json:"name"`
	Category    string        `json:"category"`
	Description string        `json:"description"`
	Location    string        `json:"location"`
	Capacity    int           `json:"capacity"`
	Timezone    string        `json:"timezone"`
	IsActive    *bool         `json:"isActive"`
	Windows     []WindowInput `json:"availabilityWindows"`
}

type UpdateResourceInput struct {
	Name        *string       `json:"name"`
	Category    *string       `json:"category"`
	Description *string       `json:"description"`
	Location    *string       `json:"location"`
	Capacity    *int          `json:"capacity"`
	Timezone    *string       `json:"timezone"`
	IsActive    *bool         `json:"isActive"`
	Windows     []WindowInput `json:"availabilityWindows"`
}
