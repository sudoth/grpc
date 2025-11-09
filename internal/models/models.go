package models

import (
	"time"
)

type Author struct {
	ID        string    `gorm:"primaryKey;type:uuid"`
	Nickname  string    `gorm:"not null"`
	AvatarURL string    `gorm:"type:text"`
	CreatedAt time.Time `gorm:"autoCreateTime"`
	UpdatedAt time.Time `gorm:"autoUpdateTime"`
}

type Post struct {
	ID        string    `gorm:"primaryKey;type:uuid"`
	AuthorID  string    `gorm:"type:uuid;not null;index"`
	Author    Author    `gorm:"foreignKey:AuthorID"`
	Body      string    `gorm:"type:text;not null"`
	CreatedAt time.Time `gorm:"autoCreateTime;index"`
	UpdatedAt time.Time `gorm:"autoUpdateTime"`
}
