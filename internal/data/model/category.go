package model

import "time"

// Category is the persistent category model.
type Category struct {
	ID        uint32    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
	Name      string    `gorm:"column:name;type:varchar(255);not null;uniqueIndex;comment:category name"`
	Slug      string    `gorm:"column:slug;type:varchar(255);not null;uniqueIndex;comment:category URL slug"`
}
