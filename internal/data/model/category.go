package model

import "time"

// Category is the persistent category model. Schema details are owned by the
// versioned SQL migrations.
type Category struct {
	ID        uint32 `gorm:"primaryKey"`
	CreatedAt time.Time
	UpdatedAt time.Time
	Name      string
	Slug      string
}
