package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sudoth/grpc/internal/models"
)

type RedisRepository struct {
	client *redis.Client
}

func NewRedisRepository(client *redis.Client) *RedisRepository {
	return &RedisRepository{client: client}
}

// GetLikesCount возвращает количество лайков для постов
func (r *RedisRepository) GetLikesCount(ctx context.Context, postIDs []string) (map[string]int32, error) {
	result := make(map[string]int32)

	// Используем pipeline для оптимизации запросов, чтобы у нас был один сетевой вызов
	pipe := r.client.Pipeline()
	cmds := make(map[string]*redis.StringCmd)

	for _, postID := range postIDs {
		cmds[postID] = pipe.HGet(ctx, "post_likes", postID)
	}

	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return nil, fmt.Errorf("failed to get likes count: %w", err)
	}

	for postID, cmd := range cmds {
		count, err := cmd.Int()
		if err == redis.Nil {
			result[postID] = 0
		} else if err != nil {
			result[postID] = 0 // Возвращаем 0 в случае ошибки
		} else {
			result[postID] = int32(count)
		}
	}

	return result, nil
}

// GetLikedFlags возвращает флаги лайкнутости для текущего пользователя
func (r *RedisRepository) GetLikedFlags(ctx context.Context, postIDs []string, userID string) (map[string]bool, error) {
	result := make(map[string]bool)

	// Используем pipeline для оптимизации запросов, чтобы у нас был один сетевой вызов
	pipe := r.client.Pipeline()
	cmds := make(map[string]*redis.BoolCmd)

	for _, postID := range postIDs {
		key := "post_likes_users:" + postID
		cmds[postID] = pipe.SIsMember(ctx, key, userID)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return nil, fmt.Errorf("failed to get liked flags: %w", err)
	}

	for postID, cmd := range cmds {
		liked, err := cmd.Result()
		if err != nil {
			result[postID] = false // Возвращаем false в случае ошибки
		} else {
			result[postID] = liked
		}
	}

	return result, nil
}

// LikePost ставит лайк на пост, если пользователь его еще не лайкал
func (r *RedisRepository) LikePost(ctx context.Context, postID, userID string) error {
	key := "post_likes_users:" + postID

	// Проверяем, не лайкал ли уже пользователь
	alreadyLiked, err := r.client.SIsMember(ctx, key, userID).Result()
	if err != nil {
		return fmt.Errorf("failed to check like status: %w", err)
	}

	if alreadyLiked {
		return fmt.Errorf("user %s already liked post %s", userID, postID)
	}

	_, err = r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		// Добавляем пользователя в SET лайкнувших
		if err := pipe.SAdd(ctx, key, userID).Err(); err != nil {
			return err
		}

		// Увеличиваем счетчик лайков
		if err := pipe.HIncrBy(ctx, "post_likes", postID, 1).Err(); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to like post: %w", err)
	}

	// Инвалидируем кеш главной страницы
	go r.InvalidateMainPageCache(context.Background())

	return nil
}

// UnlikePost убирает лайк с поста, если пользователь лайкал
func (r *RedisRepository) UnlikePost(ctx context.Context, postID, userID string) error {
	key := "post_likes_users:" + postID

	// Проверяем, лайкал ли пользователь
	alreadyLiked, err := r.client.SIsMember(ctx, key, userID).Result()
	if err != nil {
		return fmt.Errorf("failed to check like status: %w", err)
	}

	if !alreadyLiked {
		return fmt.Errorf("user %s didn't like post %s", userID, postID)
	}

	// Используем пайп для синхронности действий
	_, err = r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		// Удаляем пользователя из SET лайкнувших
		if err := pipe.SRem(ctx, key, userID).Err(); err != nil {
			return err
		}

		// Уменьшаем счетчик лайков
		if err := pipe.HIncrBy(ctx, "post_likes", postID, -1).Err(); err != nil {
			return err
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to unlike post: %w", err)
	}

	// Инвалидируем кеш главной страницы, так как количество лайков изменилось
	go r.InvalidateMainPageCache(context.Background())

	return nil
}

// GetPostLikes возвращает всех пользователей, лайкнувших пост
func (r *RedisRepository) GetPostLikes(ctx context.Context, postID string) ([]string, error) {
	key := "post_likes_users:" + postID
	return r.client.SMembers(ctx, key).Result()
}

// GetPostLikesCount возвращает количество лайков для одного поста
func (r *RedisRepository) GetPostLikesCount(ctx context.Context, postID string) (int32, error) {
	count, err := r.client.HGet(ctx, "post_likes", postID).Int()
	if err == redis.Nil {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get post likes count: %w", err)
	}
	return int32(count), nil
}

// CacheMainPage кеширует главную страницу
func (r *RedisRepository) CacheMainPage(ctx context.Context, posts []models.Post) error {
	data, err := json.Marshal(posts)
	if err != nil {
		return fmt.Errorf("failed to marshal posts: %w", err)
	}

	// Кешируем на 1 минуту
	if err := r.client.Set(ctx, "main_page_cache", data, time.Minute).Err(); err != nil {
		return fmt.Errorf("failed to cache main page: %w", err)
	}

	return nil
}

// GetCachedMainPage возвращает закешированную главную страницу
func (r *RedisRepository) GetCachedMainPage(ctx context.Context) ([]models.Post, error) {
	data, err := r.client.Get(ctx, "main_page_cache").Bytes()
	if err == redis.Nil {
		return nil, nil // Кеш не найден
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get cached main page: %w", err)
	}

	var posts []models.Post
	if err := json.Unmarshal(data, &posts); err != nil {
		return nil, fmt.Errorf("failed to unmarshal cached posts: %w", err)
	}

	return posts, nil
}

// InvalidateMainPageCache инвалидирует кеш главной страницы
func (r *RedisRepository) InvalidateMainPageCache(ctx context.Context) error {
	if err := r.client.Del(ctx, "main_page_cache").Err(); err != nil {
		return fmt.Errorf("failed to invalidate main page cache: %w", err)
	}
	return nil
}

// ClearPostLikes полностью очищает данные о лайках поста
func (r *RedisRepository) ClearPostLikes(ctx context.Context, postID string) error {
	_, err := r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HDel(ctx, "post_likes", postID)
		pipe.Del(ctx, "post_likes_users:"+postID)
		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to clear post likes: %w", err)
	}

	return nil
}

// HealthCheck проверяет подключение к Redis
func (r *RedisRepository) HealthCheck(ctx context.Context) error {
	if err := r.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis health check failed: %w", err)
	}
	return nil
}
