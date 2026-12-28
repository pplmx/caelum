package model

import "time"

// Tag is the persistent tag model. Schema details are owned by the versioned
// SQL migrations.
type Tag struct {
	ID        uint32 `gorm:"primaryKey"`
	CreatedAt time.Time
	UpdatedAt time.Time
	Name      string
	Slug      string
}
