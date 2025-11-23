package middleware

import (
	"context"
	"time"

	"github.com/sudoth/grpc/internal/logger"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// Логируем входящие gRPC запросы в консоль
func LoggingInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()

	userID := "anonymous"
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if userIDs := md.Get("x-user-id"); len(userIDs) > 0 {
			userID = userIDs[0]
		}
	}

	log := logger.WithRequest(info.FullMethod, userID)
	log.Info("gRPC request started")

	resp, err := handler(ctx, req)

	duration := time.Since(start)
	if err != nil {
		log.Error("gRPC request failed",
			zap.Error(err),
			zap.Duration("duration", duration))
	} else {
		log.Info("gRPC request completed",
			zap.Duration("duration", duration))
	}

	return resp, err
}
