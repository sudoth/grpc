package middleware

import (
	"context"
	"time"

	"github.com/sudoth/grpc/internal/logger"
	"go.uber.org/zap"
)

// Логируем Redis операции в консоль
func RedisLoggingInterceptor(ctx context.Context, operation string, postIDs []string, userID string, fn func() error) error {
	start := time.Now()

	log := logger.Log.With(
		zap.String("component", "redis"),
		zap.String("operation", operation),
		zap.Strings("post_ids", postIDs),
		zap.String("user_id", userID),
	)

	log.Info("Redis operation started")

	err := fn()

	duration := time.Since(start)
	if err != nil {
		log.Error("Redis operation failed",
			zap.Error(err),
			zap.Duration("duration", duration))
	} else {
		log.Info("Redis operation completed",
			zap.Duration("duration", duration),
			zap.Int("posts_count", len(postIDs)))
	}

	return err
}
