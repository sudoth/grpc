package middleware

import (
	"context"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// Логируем входящие grpc запросы
func LoggingInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()

	log.Printf("===== gRPC START: %s", info.FullMethod)

	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if userIDs := md.Get("x-user-id"); len(userIDs) > 0 {
			log.Printf("   User: %s", userIDs[0])
		}
	}

	resp, err := handler(ctx, req)

	duration := time.Since(start)
	status := "SUCCESS"
	if err != nil {
		status = "ERROR"
	}

	log.Printf("===== %s gRPC END: %s, duration: %v", status, info.FullMethod, duration)

	return resp, err
}
