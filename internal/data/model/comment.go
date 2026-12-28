package model

import "time"

// Comment is the persistent comment model. Schema details are owned by the
// versioned SQL migrations.
type Comment struct {
	ID        uint32 `gorm:"primaryKey"`
	CreatedAt time.Time
	UpdatedAt time.Time
	Content   string
	PostID    uint32
	ParentID  *uint32
	Rating    int32
	Nickname  string
	Email     string
	Website   string
}
