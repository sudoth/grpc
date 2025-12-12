package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	pb "github.com/sudoth/grpc/api"
	"github.com/sudoth/grpc/internal/models"
)

func TestGetPosts_FromDB_NonDefaultParams(t *testing.T) {
	pgMock := new(PostgresRepoMock)
	redisMock := new(RedisRepoMock)

	svc := NewBlogService(pgMock, redisMock)

	dbPosts := []models.Post{
		{ID: "1", Body: "from db"},
	}

	pgMock.
		On("GetPosts", mock.Anything, 5, 2).
		Return(dbPosts, nil).
		Once()

	resp, err := svc.GetPosts(context.Background(), &pb.GetPostsRequest{
		Limit:  5,
		Offset: 2,
	})

	require.NoError(t, err)
	require.Len(t, resp.Posts, 1)
	require.Equal(t, "from db", resp.Posts[0].Body)

	pgMock.AssertExpectations(t)
	redisMock.AssertNotCalled(t, "GetCachedMainPage")
}

func TestGetPosts_FromCache_DefaultParams(t *testing.T) {
	pgMock := new(PostgresRepoMock)
	redisMock := new(RedisRepoMock)

	svc := NewBlogService(pgMock, redisMock)

	cachedPosts := []models.Post{
		{ID: "cached", Body: "from redis"},
	}

	redisMock.
		On("GetCachedMainPage", mock.Anything).
		Return(cachedPosts, nil).
		Once()

	resp, err := svc.GetPosts(context.Background(), &pb.GetPostsRequest{})

	require.NoError(t, err)
	require.Len(t, resp.Posts, 1)
	require.Equal(t, "from redis", resp.Posts[0].Body)

	pgMock.AssertNotCalled(t, "GetPosts")
	redisMock.AssertExpectations(t)
}
