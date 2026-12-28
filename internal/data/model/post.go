package model

import "time"

// Post is the persistent blog post model. Schema details are owned by the
// versioned SQL migrations.
type Post struct {
	ID         uint32 `gorm:"primaryKey"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
	Title      string
	Content    string
	Slug       string
	Status     string
	Author     string
	CategoryID *uint32
	Category   *Category `gorm:"foreignKey:CategoryID"`
}

// PostTag links posts and tags.
type PostTag struct {
	PostID uint32 `gorm:"primaryKey"`
	TagID  uint32 `gorm:"primaryKey"`
}
