package service

import (
	"context"

	"github.com/stretchr/testify/mock"
	"github.com/sudoth/grpc/internal/models"
)

type PostgresRepoMock struct {
	mock.Mock
}

func (m *PostgresRepoMock) GetPosts(ctx context.Context, limit, offset int) ([]models.Post, error) {
	args := m.Called(ctx, limit, offset)
	return args.Get(0).([]models.Post), args.Error(1)
}

func (m *PostgresRepoMock) GetPostByID(ctx context.Context, id string) (*models.Post, error) {
	panic("not implemented")
}

func (m *PostgresRepoMock) CreatePost(ctx context.Context, post *models.Post) error {
	panic("not implemented")
}

func (m *PostgresRepoMock) UpdatePost(ctx context.Context, post *models.Post) error {
	panic("not implemented")
}

func (m *PostgresRepoMock) DeletePost(ctx context.Context, id string) error {
	panic("not implemented")
}

func (m *PostgresRepoMock) GetAuthorByID(ctx context.Context, id string) (*models.Author, error) {
	panic("not implemented")
}

func (m *PostgresRepoMock) CreateAuthor(ctx context.Context, author *models.Author) error {
	panic("not implemented")
}

func (m *PostgresRepoMock) GetOrCreateAuthor(
	ctx context.Context,
	userID, nickname, avatarURL string,
) (*models.Author, error) {
	panic("not implemented")
}

type RedisRepoMock struct {
	mock.Mock
}

func (m *RedisRepoMock) GetCachedMainPage(ctx context.Context) ([]models.Post, error) {
	args := m.Called(ctx)
	return args.Get(0).([]models.Post), args.Error(1)
}

func (m *RedisRepoMock) CacheMainPage(ctx context.Context, posts []models.Post) error {
	panic("not implemented")
}

func (m *RedisRepoMock) InvalidateMainPageCache(ctx context.Context) error {
	panic("not implemented")
}

func (m *RedisRepoMock) GetLikesCount(ctx context.Context, postIDs []string) (map[string]int32, error) {
	return nil, nil
}

func (m *RedisRepoMock) GetLikedFlags(ctx context.Context, postIDs []string, userID string) (map[string]bool, error) {
	return nil, nil
}

func (m *RedisRepoMock) LikePost(ctx context.Context, postID, userID string) error {
	panic("not implemented")
}

func (m *RedisRepoMock) UnlikePost(ctx context.Context, postID, userID string) error {
	panic("not implemented")
}

func (m *RedisRepoMock) ClearPostLikes(ctx context.Context, postID string) error {
	panic("not implemented")
}
