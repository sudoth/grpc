package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sudoth/grpc/internal/middleware"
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
	var result map[string]int32
	var err error

	userID := "unknown" // Можно достать из контекста если нужно

	middleware.RedisLoggingInterceptor(ctx, "get_likes_count", postIDs, userID, func() error {
		result = make(map[string]int32)

		// Используем pipeline для оптимизации запросов, чтобы у нас был один сетевой вызов
		pipe := r.client.Pipeline()
		cmds := make(map[string]*redis.StringCmd)

		for _, postID := range postIDs {
			cmds[postID] = pipe.HGet(ctx, "post_likes", postID)
		}

		if _, execErr := pipe.Exec(ctx); execErr != nil && execErr != redis.Nil {
			err = fmt.Errorf("failed to get likes count: %w", execErr)
			return err
		}

		for postID, cmd := range cmds {
			count, cmdErr := cmd.Int()
			if cmdErr == redis.Nil {
				result[postID] = 0
			} else if cmdErr != nil {
				result[postID] = 0 // Возвращаем 0 в случае ошибки
			} else {
				result[postID] = int32(count)
			}
		}

		return nil
	})

	return result, err
}

// GetLikedFlags возвращает флаги лайкнутости для текущего пользователя
func (r *RedisRepository) GetLikedFlags(ctx context.Context, postIDs []string, userID string) (map[string]bool, error) {
	var result map[string]bool
	var err error

	middleware.RedisLoggingInterceptor(ctx, "get_liked_flags", postIDs, userID, func() error {
		result = make(map[string]bool)

		// Используем pipeline для оптимизации запросов, чтобы у нас был один сетевой вызов
		pipe := r.client.Pipeline()
		cmds := make(map[string]*redis.BoolCmd)

		for _, postID := range postIDs {
			key := "post_likes_users:" + postID
			cmds[postID] = pipe.SIsMember(ctx, key, userID)
		}

		if _, execErr := pipe.Exec(ctx); execErr != nil {
			err = fmt.Errorf("failed to get liked flags: %w", execErr)
			return err
		}

		for postID, cmd := range cmds {
			liked, cmdErr := cmd.Result()
			if cmdErr != nil {
				result[postID] = false // Возвращаем false в случае ошибки
			} else {
				result[postID] = liked
			}
		}

		return nil
	})

	return result, err
}

// LikePost ставит лайк на пост, если пользователь его еще не лайкал
func (r *RedisRepository) LikePost(ctx context.Context, postID, userID string) error {
	var err error

	middleware.RedisLoggingInterceptor(ctx, "like_post", []string{postID}, userID, func() error {
		key := "post_likes_users:" + postID

		// Проверяем, не лайкал ли уже пользователь
		alreadyLiked, checkErr := r.client.SIsMember(ctx, key, userID).Result()
		if checkErr != nil {
			err = fmt.Errorf("failed to check like status: %w", checkErr)
			return err
		}

		if alreadyLiked {
			err = fmt.Errorf("user %s already liked post %s", userID, postID)
			return err
		}

		_, txErr := r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			// Добавляем пользователя в SET лайкнувших
			if txErr := pipe.SAdd(ctx, key, userID).Err(); txErr != nil {
				return txErr
			}

			// Увеличиваем счетчик лайков
			if txErr := pipe.HIncrBy(ctx, "post_likes", postID, 1).Err(); txErr != nil {
				return txErr
			}

			return nil
		})

		if txErr != nil {
			err = fmt.Errorf("failed to like post: %w", txErr)
			return err
		}

		// Инвалидируем кеш главной страницы
		go r.InvalidateMainPageCache(context.Background())

		return nil
	})

	return err
}

// UnlikePost убирает лайк с поста, если пользователь лайкал
func (r *RedisRepository) UnlikePost(ctx context.Context, postID, userID string) error {
	var err error

	middleware.RedisLoggingInterceptor(ctx, "unlike_post", []string{postID}, userID, func() error {
		key := "post_likes_users:" + postID

		// Проверяем, лайкал ли пользователь
		alreadyLiked, checkErr := r.client.SIsMember(ctx, key, userID).Result()
		if checkErr != nil {
			err = fmt.Errorf("failed to check like status: %w", checkErr)
			return err
		}

		if !alreadyLiked {
			err = fmt.Errorf("user %s didn't like post %s", userID, postID)
			return err
		}

		// Используем пайп для синхронности действий
		_, txErr := r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			// Удаляем пользователя из SET лайкнувших
			if txErr := pipe.SRem(ctx, key, userID).Err(); txErr != nil {
				return txErr
			}

			// Уменьшаем счетчик лайков
			if txErr := pipe.HIncrBy(ctx, "post_likes", postID, -1).Err(); txErr != nil {
				return txErr
			}

			return nil
		})

		if txErr != nil {
			err = fmt.Errorf("failed to unlike post: %w", txErr)
			return err
		}

		// Инвалидируем кеш главной страницы, так как количество лайков изменилось
		go r.InvalidateMainPageCache(context.Background())

		return nil
	})

	return err
}

// GetPostLikes возвращает всех пользователей, лайкнувших пост
func (r *RedisRepository) GetPostLikes(ctx context.Context, postID string) ([]string, error) {
	var result []string
	var err error

	middleware.RedisLoggingInterceptor(ctx, "get_post_likes", []string{postID}, "unknown", func() error {
		key := "post_likes_users:" + postID
		result, err = r.client.SMembers(ctx, key).Result()
		return err
	})

	return result, err
}

// GetPostLikesCount возвращает количество лайков для одного поста
func (r *RedisRepository) GetPostLikesCount(ctx context.Context, postID string) (int32, error) {
	var result int32
	var err error

	middleware.RedisLoggingInterceptor(ctx, "get_post_likes_count", []string{postID}, "unknown", func() error {
		count, countErr := r.client.HGet(ctx, "post_likes", postID).Int()
		if countErr == redis.Nil {
			result = 0
			return nil
		}
		if countErr != nil {
			err = fmt.Errorf("failed to get post likes count: %w", countErr)
			return err
		}
		result = int32(count)
		return nil
	})

	return result, err
}

// CacheMainPage кеширует главную страницу
func (r *RedisRepository) CacheMainPage(ctx context.Context, posts []models.Post) error {
	var err error

	postIDs := make([]string, len(posts))
	for i, post := range posts {
		postIDs[i] = post.ID
	}

	middleware.RedisLoggingInterceptor(ctx, "cache_main_page", postIDs, "system", func() error {
		data, marshalErr := json.Marshal(posts)
		if marshalErr != nil {
			err = fmt.Errorf("failed to marshal posts: %w", marshalErr)
			return err
		}

		// Кешируем на 1 минуту
		if cacheErr := r.client.Set(ctx, "main_page_cache", data, time.Minute).Err(); cacheErr != nil {
			err = fmt.Errorf("failed to cache main page: %w", cacheErr)
			return err
		}

		return nil
	})

	return err
}

// GetCachedMainPage возвращает закешированную главную страницу
func (r *RedisRepository) GetCachedMainPage(ctx context.Context) ([]models.Post, error) {
	var result []models.Post
	var err error

	middleware.RedisLoggingInterceptor(ctx, "get_cached_main_page", []string{}, "unknown", func() error {
		data, getErr := r.client.Get(ctx, "main_page_cache").Bytes()
		if getErr == redis.Nil {
			result = nil
			return nil
		}
		if getErr != nil {
			err = fmt.Errorf("failed to get cached main page: %w", getErr)
			return err
		}

		var posts []models.Post
		if unmarshalErr := json.Unmarshal(data, &posts); unmarshalErr != nil {
			err = fmt.Errorf("failed to unmarshal cached posts: %w", unmarshalErr)
			return err
		}

		result = posts
		return nil
	})

	return result, err
}

// InvalidateMainPageCache инвалидирует кеш главной страницы
func (r *RedisRepository) InvalidateMainPageCache(ctx context.Context) error {
	var err error

	middleware.RedisLoggingInterceptor(ctx, "invalidate_main_page_cache", []string{}, "system", func() error {
		if delErr := r.client.Del(ctx, "main_page_cache").Err(); delErr != nil {
			err = fmt.Errorf("failed to invalidate main page cache: %w", delErr)
			return err
		}
		return nil
	})

	return err
}

// ClearPostLikes полностью очищает данные о лайках поста
func (r *RedisRepository) ClearPostLikes(ctx context.Context, postID string) error {
	var err error

	middleware.RedisLoggingInterceptor(ctx, "clear_post_likes", []string{postID}, "system", func() error {
		_, txErr := r.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			pipe.HDel(ctx, "post_likes", postID)
			pipe.Del(ctx, "post_likes_users:"+postID)
			return nil
		})

		if txErr != nil {
			err = fmt.Errorf("failed to clear post likes: %w", txErr)
			return err
		}

		return nil
	})

	return err
}

// HealthCheck проверяет подключение к Redis
func (r *RedisRepository) HealthCheck(ctx context.Context) error {
	var err error

	middleware.RedisLoggingInterceptor(ctx, "health_check", []string{}, "system", func() error {
		if pingErr := r.client.Ping(ctx).Err(); pingErr != nil {
			err = fmt.Errorf("redis health check failed: %w", pingErr)
			return err
		}
		return nil
	})

	return err
}
