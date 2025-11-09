package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	pb "github.com/sudoth/grpc/api"
	"github.com/sudoth/grpc/internal/models"
	"github.com/sudoth/grpc/internal/repository"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type BlogService struct {
	pb.UnimplementedBlogServiceServer
	postgresRepo *repository.PostgresRepository
	redisRepo    *repository.RedisRepository
}

// Конструктор
func NewBlogService(postgresRepo *repository.PostgresRepository, redisRepo *repository.RedisRepository) *BlogService {
	return &BlogService{
		postgresRepo: postgresRepo,
		redisRepo:    redisRepo,
	}
}

// Получить посты
func (s *BlogService) GetPosts(ctx context.Context, req *pb.GetPostsRequest) (*pb.GetPostsResponse, error) {
	userID := getUserIDFromContext(ctx)
	limit := int(req.GetLimit())
	offset := int(req.GetOffset())

	// Устанавливаем дефолтные значения
	if limit == 0 {
		limit = 10
	}
	if offset < 0 {
		offset = 0
	}

	var posts []models.Post
	var err error

	// Кеш только для главной страницы
	if offset == 0 && limit == 10 {
		posts, err = s.redisRepo.GetCachedMainPage(ctx)
		// Если кеш пустой ИЛИ ошибка - берем из БД
		if err != nil || posts == nil || len(posts) == 0 {
			posts, err = s.postgresRepo.GetPosts(ctx, limit, offset)
			if err == nil && len(posts) > 0 {
				go s.redisRepo.CacheMainPage(context.Background(), posts)
			}
		}
	} else {
		posts, err = s.postgresRepo.GetPosts(ctx, limit, offset)
	}

	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to get posts: %v", err))
	}

	// Получаем данные о лайках из Redis
	postIDs := make([]string, len(posts))
	for i, post := range posts {
		postIDs[i] = post.ID
	}

	// Получаем счетчики лайков и флаги
	likesCount, likesErr := s.redisRepo.GetLikesCount(ctx, postIDs)
	likedFlags, flagsErr := s.redisRepo.GetLikedFlags(ctx, postIDs, userID)

	// Логируем ошибки Redis
	if likesErr != nil {
		fmt.Printf("Warning: failed to get likes count: %v\n", likesErr)
	}
	if flagsErr != nil {
		fmt.Printf("Warning: failed to get liked flags: %v\n", flagsErr)
	}

	// Конвертируем модели GORM в protobuf
	pbPosts := make([]*pb.Post, len(posts))
	for i, post := range posts {
		// Устанавливаем дефолтные значения
		likeCount := int32(0)
		likedByUser := false

		// Берем данные из Redis если они есть
		if likesCount != nil {
			if count, exists := likesCount[post.ID]; exists {
				likeCount = count
			}
		}
		if likedFlags != nil {
			if flag, exists := likedFlags[post.ID]; exists {
				likedByUser = flag
			}
		}

		pbPosts[i] = &pb.Post{
			Id:          post.ID,
			Author:      &pb.Author{Id: post.Author.ID, Nickname: post.Author.Nickname, AvatarUrl: post.Author.AvatarURL},
			Body:        post.Body,
			CreatedAt:   post.CreatedAt.Format(time.RFC3339),
			LikesCount:  likeCount,
			LikedByUser: likedByUser,
		}
	}

	return &pb.GetPostsResponse{Posts: pbPosts}, nil
}

// Создать пост
func (s *BlogService) CreatePost(ctx context.Context, req *pb.CreatePostRequest) (*pb.CreatePostResponse, error) {
	userID := getUserIDFromContext(ctx)

	if req.GetBody() == "" {
		return nil, status.Error(codes.InvalidArgument, "post body cannot be empty")
	}

	// Создаем или получаем автора
	author, err := s.postgresRepo.GetOrCreateAuthor(
		ctx,
		userID,
		"user-"+userID,
		"https://avatarochki.gov/150?img=37",
	)
	if err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to get/create author: %v", err))
	}

	// Создаем пост с UUID
	newPost := &models.Post{
		ID:       uuid.New().String(),
		AuthorID: author.ID,
		Author:   *author,
		Body:     req.GetBody(),
	}

	if err := s.postgresRepo.CreatePost(ctx, newPost); err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to create post: %v", err))
	}

	// Инвалидируем кеш главной страницы
	go s.redisRepo.InvalidateMainPageCache(context.Background())

	// Переводим в protobuf ответ
	pbPost := &pb.Post{
		Id:          newPost.ID,
		Author:      &pb.Author{Id: author.ID, Nickname: author.Nickname, AvatarUrl: author.AvatarURL},
		Body:        newPost.Body,
		CreatedAt:   newPost.CreatedAt.Format(time.RFC3339),
		LikesCount:  0,
		LikedByUser: false,
	}

	return &pb.CreatePostResponse{Post: pbPost}, nil
}

// Редактировать пост
func (s *BlogService) EditPost(ctx context.Context, req *pb.EditPostRequest) (*pb.EditPostResponse, error) {
	userID := getUserIDFromContext(ctx)

	if req.GetBody() == "" {
		return nil, status.Error(codes.InvalidArgument, "post body cannot be empty")
	}

	// Получаем пост для проверки существования и авторства
	post, err := s.postgresRepo.GetPostByID(ctx, req.GetPostId())
	if err != nil {
		return nil, status.Error(codes.NotFound, fmt.Sprintf("post not found: %v", err))
	}

	// Проверяем, что пользователь является автором поста
	if post.AuthorID != userID {
		return nil, status.Error(codes.PermissionDenied, "you can only edit your own posts")
	}

	// Обновляем пост
	post.Body = req.GetBody()
	post.UpdatedAt = time.Now()

	if err := s.postgresRepo.UpdatePost(ctx, post); err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to update post: %v", err))
	}

	// Инвалидируем кеш главной страницы
	go s.redisRepo.InvalidateMainPageCache(context.Background())

	// Получаем счеттчики лайков и флаги
	likesCount, _ := s.redisRepo.GetLikesCount(ctx, []string{post.ID})
	likedFlags, _ := s.redisRepo.GetLikedFlags(ctx, []string{post.ID}, userID)

	likeCount := int32(0)
	likedByUser := false
	if likesCount != nil {
		likeCount = likesCount[post.ID]
	}
	if likedFlags != nil {
		likedByUser = likedFlags[post.ID]
	}

	// Переводим в protobuf
	pbPost := &pb.Post{
		Id:          post.ID,
		Author:      &pb.Author{Id: post.Author.ID, Nickname: post.Author.Nickname, AvatarUrl: post.Author.AvatarURL},
		Body:        post.Body,
		CreatedAt:   post.CreatedAt.Format(time.RFC3339),
		LikesCount:  likeCount,
		LikedByUser: likedByUser,
	}

	return &pb.EditPostResponse{Post: pbPost}, nil
}

// Удалить пост
func (s *BlogService) DeletePost(ctx context.Context, req *pb.DeletePostRequest) (*pb.DeletePostResponse, error) {
	userID := getUserIDFromContext(ctx)

	// Получаем пост для проверки авторства
	post, err := s.postgresRepo.GetPostByID(ctx, req.GetPostId())
	if err != nil {
		return nil, status.Error(codes.NotFound, fmt.Sprintf("post not found: %v", err))
	}

	// Проверяем, что пользователь является автором поста
	if post.AuthorID != userID {
		return nil, status.Error(codes.PermissionDenied, "you can only delete your own posts")
	}

	// Удаляем пост
	if err := s.postgresRepo.DeletePost(ctx, req.GetPostId()); err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to delete post: %v", err))
	}

	// Инвалидируем кеш главной страницы
	go s.redisRepo.InvalidateMainPageCache(context.Background())

	// Очищаем данные о лайках в Redis
	go func() {
		s.redisRepo.ClearPostLikes(context.Background(), req.GetPostId())
	}()

	return &pb.DeletePostResponse{Ok: true}, nil
}

// Поставить лайк
func (s *BlogService) LikePost(ctx context.Context, req *pb.LikeRequest) (*pb.LikeResponse, error) {
	userID := getUserIDFromContext(ctx)

	// Проверяем существование поста
	post, err := s.postgresRepo.GetPostByID(ctx, req.GetPostId())
	if err != nil {
		return nil, status.Error(codes.NotFound, fmt.Sprintf("post not found: %v", err))
	}

	// Ставим лайк в Redis
	if err := s.redisRepo.LikePost(ctx, req.GetPostId(), userID); err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to like post: %v", err))
	}

	// Инвалидируем кеш главной страницы
	go s.redisRepo.InvalidateMainPageCache(context.Background())

	// Получаем актуальные данные о лайках
	likesCount, _ := s.redisRepo.GetLikesCount(ctx, []string{post.ID})

	likeCount := int32(0)
	if likesCount != nil {
		likeCount = likesCount[post.ID]
	}

	// Переводим в protobuf
	pbPost := &pb.Post{
		Id:          post.ID,
		Author:      &pb.Author{Id: post.Author.ID, Nickname: post.Author.Nickname, AvatarUrl: post.Author.AvatarURL},
		Body:        post.Body,
		CreatedAt:   post.CreatedAt.Format(time.RFC3339),
		LikesCount:  likeCount,
		LikedByUser: true, // Пользователь только что лайкнул
	}

	return &pb.LikeResponse{Post: pbPost}, nil
}

// Убрать лайк
func (s *BlogService) UnlikePost(ctx context.Context, req *pb.LikeRequest) (*pb.LikeResponse, error) {
	userID := getUserIDFromContext(ctx)

	// Проверяем существование поста
	post, err := s.postgresRepo.GetPostByID(ctx, req.GetPostId())
	if err != nil {
		return nil, status.Error(codes.NotFound, fmt.Sprintf("post not found: %v", err))
	}

	// Убираем лайк в Redis
	if err := s.redisRepo.UnlikePost(ctx, req.GetPostId(), userID); err != nil {
		return nil, status.Error(codes.Internal, fmt.Sprintf("failed to unlike post: %v", err))
	}

	// Инвалидируем кеш главной страницы
	go s.redisRepo.InvalidateMainPageCache(context.Background())

	// Получаем актуальные данные о лайках
	likesCount, _ := s.redisRepo.GetLikesCount(ctx, []string{post.ID})

	likeCount := int32(0)
	if likesCount != nil {
		likeCount = likesCount[post.ID]
	}

	// Переводим в protobuf
	pbPost := &pb.Post{
		Id:          post.ID,
		Author:      &pb.Author{Id: post.Author.ID, Nickname: post.Author.Nickname, AvatarUrl: post.Author.AvatarURL},
		Body:        post.Body,
		CreatedAt:   post.CreatedAt.Format(time.RFC3339),
		LikesCount:  likeCount,
		LikedByUser: false, // Пользователь только что убрал лайк
	}

	return &pb.LikeResponse{Post: pbPost}, nil
}

// Получить user ID
func getUserIDFromContext(ctx context.Context) string {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if userIDs := md.Get("x-user-id"); len(userIDs) > 0 && userIDs[0] != "" {
			userID := userIDs[0]

			// Если userID уже UUID - возвращаем как есть
			if _, err := uuid.Parse(userID); err == nil {
				return userID
			}

			// Если это строка ("alice"), генерируем детерминированный UUID
			return uuid.NewSHA1(uuid.Nil, []byte(userID)).String()
		}
	}
	return uuid.New().String() // Для анонимных пользователей
}
