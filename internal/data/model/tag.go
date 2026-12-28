package model

import "time"

// Tag is the persistent tag model.
type Tag struct {
	ID        uint32    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
	Name      string    `gorm:"column:name;type:varchar(255);not null;uniqueIndex;comment:tag name"`
	Slug      string    `gorm:"column:slug;type:varchar(255);not null;uniqueIndex;comment:tag URL slug"`
}
