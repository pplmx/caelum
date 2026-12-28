package model

import "time"

// Post is the persistent blog post model.
type Post struct {
	ID         uint32    `gorm:"primaryKey"`
	CreatedAt  time.Time `gorm:"not null"`
	UpdatedAt  time.Time `gorm:"not null"`
	Title      string    `gorm:"column:title;type:varchar(255);not null;comment:post title"`
	Content    string    `gorm:"column:content;type:text;not null;comment:post content"`
	Slug       string    `gorm:"column:slug;type:varchar(255);not null;uniqueIndex;comment:post URL slug"`
	Status     string    `gorm:"column:status;type:varchar(32);not null;default:'draft';index;check:status IN ('draft','published','archived');comment:post status"`
	Author     string    `gorm:"column:author;type:varchar(255);not null;default:'';index;comment:post author"`
	CategoryID *uint32   `gorm:"column:category_id;index"`
	Category   *Category `gorm:"foreignKey:CategoryID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL"`
}

// PostTag links posts and tags.
type PostTag struct {
	PostID uint32 `gorm:"primaryKey"`
	TagID  uint32 `gorm:"primaryKey;index"`
	Post   Post   `gorm:"foreignKey:PostID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	Tag    Tag    `gorm:"foreignKey:TagID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
}
