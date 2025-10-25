package service

import (
	"context"
	"fmt"
	"time"

	pb "github.com/sudoth/grpc/api"
	"google.golang.org/grpc/metadata"
)

type BlogService struct {
	pb.UnimplementedBlogServiceServer
	posts []*pb.Post
}

// Конструктор
func NewBlogService() *BlogService {
	return &BlogService{
		posts: []*pb.Post{
			{
				Id: "1",
				Author: &pb.Author{
					Id:        "1",
					Nickname:  "alice",
					AvatarUrl: "https://i.pravatar.cc/150?img=1",
				},
				Body:        "Welcome to my blog!",
				LikesCount:  3,
				LikedByUser: false,
				CreatedAt:   time.Now().Add(-2 * time.Hour).Format(time.RFC3339),
			},
			{
				Id: "2",
				Author: &pb.Author{
					Id:        "2",
					Nickname:  "bob",
					AvatarUrl: "https://i.pravatar.cc/150?img=2",
				},
				Body:        "Today I learned gRPC with Go",
				LikesCount:  7,
				LikedByUser: false,
				CreatedAt:   time.Now().Add(-1 * time.Hour).Format(time.RFC3339),
			},
		},
	}
}

// Получить посты
func (s *BlogService) GetPosts(ctx context.Context, req *pb.GetPostsRequest) (*pb.GetPostsResponse, error) {
	limit := int(req.GetLimit())
	offset := int(req.GetOffset())

	if limit == 0 {
		limit = len(s.posts)
	}
	if offset > len(s.posts) {
		offset = len(s.posts)
	}
	end := offset + limit
	if end > len(s.posts) {
		end = len(s.posts)
	}

	return &pb.GetPostsResponse{
		Posts: s.posts[offset:end],
	}, nil
}

// Создать пост
func (s *BlogService) CreatePost(ctx context.Context, req *pb.CreatePostRequest) (*pb.CreatePostResponse, error) {
	userID := getUserIDFromContext(ctx)

	newPost := &pb.Post{
		Id: fmt.Sprintf("%d", len(s.posts)+1),
		Author: &pb.Author{
			Id:       userID,
			Nickname: "user-" + userID,
		},
		Body:        req.GetBody(),
		LikesCount:  0,
		LikedByUser: false,
		CreatedAt:   time.Now().Format(time.RFC3339),
	}

	s.posts = append([]*pb.Post{newPost}, s.posts...)
	return &pb.CreatePostResponse{Post: newPost}, nil
}

// Редактировать пост
func (s *BlogService) EditPost(ctx context.Context, req *pb.EditPostRequest) (*pb.EditPostResponse, error) {
	for i, post := range s.posts {
		if post.Id == req.GetPostId() {
			s.posts[i].Body = req.GetBody()
			return &pb.EditPostResponse{Post: s.posts[i]}, nil
		}
	}
	return nil, fmt.Errorf("post with id %s not found", req.GetPostId())
}

// Удалить пост
func (s *BlogService) DeletePost(ctx context.Context, req *pb.DeletePostRequest) (*pb.DeletePostResponse, error) {
	for i, post := range s.posts {
		if post.Id == req.GetPostId() {
			s.posts = append(s.posts[:i], s.posts[i+1:]...)
			return &pb.DeletePostResponse{Ok: true}, nil
		}
	}
	return &pb.DeletePostResponse{Ok: false}, fmt.Errorf("post not found")
}

// Поставить лайк
func (s *BlogService) LikePost(ctx context.Context, req *pb.LikeRequest) (*pb.LikeResponse, error) {
	for i, post := range s.posts {
		if post.Id == req.GetPostId() {
			s.posts[i].LikesCount++
			s.posts[i].LikedByUser = true
			return &pb.LikeResponse{Post: s.posts[i]}, nil
		}
	}
	return nil, fmt.Errorf("post with id %s not found", req.GetPostId())
}

// Убрать лайк
func (s *BlogService) UnlikePost(ctx context.Context, req *pb.LikeRequest) (*pb.LikeResponse, error) {
	for i, post := range s.posts {
		if post.Id == req.GetPostId() && s.posts[i].LikesCount > 0 {
			s.posts[i].LikesCount--
			s.posts[i].LikedByUser = false
			return &pb.LikeResponse{Post: s.posts[i]}, nil
		}
	}
	return nil, fmt.Errorf("post with id %s not found", req.GetPostId())
}

// Вспомогательная функция для получения user ID из контекста
func getUserIDFromContext(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if userIDs := md.Get("x-user-id"); len(userIDs) > 0 {
			return userIDs[0]
		}
	}
	return "anonymous"
}
