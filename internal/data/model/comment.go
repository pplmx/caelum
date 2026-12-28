package model

import "time"

// Comment is the persistent comment model.
type Comment struct {
	ID        uint32    `gorm:"primaryKey"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
	Content   string    `gorm:"column:content;type:text;not null;comment:comment content"`
	PostID    uint32    `gorm:"column:post_id;not null;index"`
	Post      Post      `gorm:"foreignKey:PostID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	ParentID  *uint32   `gorm:"column:parent_id;index"`
	Parent    *Comment  `gorm:"foreignKey:ParentID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE"`
	Rating    int32     `gorm:"column:rating;type:int;not null;default:0;check:rating >= 0 AND rating <= 5;comment:comment rating"`
	Nickname  string    `gorm:"column:nickname;type:varchar(255);not null;default:'';comment:commenter nickname"`
	Email     string    `gorm:"column:email;type:varchar(255);not null;default:'';comment:commenter email"`
	Website   string    `gorm:"column:website;type:varchar(255);not null;default:'';comment:commenter website"`
}
