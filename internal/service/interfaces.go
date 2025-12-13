package service

import (
	"context"

	"github.com/sudoth/grpc/internal/models"
)

type PostgresRepo interface {
	GetPosts(ctx context.Context, limit, offset int) ([]models.Post, error)
	GetPostByID(ctx context.Context, id string) (*models.Post, error)
	CreatePost(ctx context.Context, post *models.Post) error
	UpdatePost(ctx context.Context, post *models.Post) error
	DeletePost(ctx context.Context, id string) error

	GetAuthorByID(ctx context.Context, id string) (*models.Author, error)
	CreateAuthor(ctx context.Context, author *models.Author) error
	GetOrCreateAuthor(ctx context.Context, userID, nickname, avatarURL string) (*models.Author, error)
}

type RedisRepo interface {
	GetLikesCount(ctx context.Context, postIDs []string) (map[string]int32, error)
	GetLikedFlags(ctx context.Context, postIDs []string, userID string) (map[string]bool, error)
	LikePost(ctx context.Context, postID, userID string) error
	UnlikePost(ctx context.Context, postID, userID string) error
	ClearPostLikes(ctx context.Context, postID string) error

	GetCachedMainPage(ctx context.Context) ([]models.Post, error)
	CacheMainPage(ctx context.Context, posts []models.Post) error
	InvalidateMainPageCache(ctx context.Context) error
}
