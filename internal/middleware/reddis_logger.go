package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisLogger struct {
	client *redis.Client
}

func NewRedisLogger(client *redis.Client) *RedisLogger {
	return &RedisLogger{client: client}
}

// Логируем запрос в Redis
func (rl *RedisLogger) LogRequest(ctx context.Context, method, userID string, startTime time.Time, err error) {
	duration := time.Since(startTime)

	logEntry := map[string]interface{}{
		"method":      method,
		"user_id":     userID,
		"timestamp":   startTime.Format(time.RFC3339),
		"duration_ms": duration.Milliseconds(),
		"status":      "success",
	}

	if err != nil {
		logEntry["status"] = "error"
		logEntry["error"] = err.Error()
	}

	data, err := json.Marshal(logEntry)
	if err != nil {
		fmt.Printf("Failed to marshal log entry: %v\n", err)
		return
	}

	key := fmt.Sprintf("request_log:%s:%d", method, startTime.UnixNano())
	rl.client.SetEx(ctx, key, string(data), 24*time.Hour)
}

// Возвращаем последние логи
func (rl *RedisLogger) GetRecentLogs(ctx context.Context, method string, limit int64) ([]map[string]interface{}, error) {
	pattern := fmt.Sprintf("request_log:%s:*", method)

	keys, err := rl.client.Keys(ctx, pattern).Result()
	if err != nil {
		return nil, err
	}

	if int64(len(keys)) > limit {
		keys = keys[:limit]
	}

	var logs []map[string]interface{}
	for _, key := range keys {
		data, err := rl.client.Get(ctx, key).Result()
		if err != nil {
			continue
		}

		var logEntry map[string]interface{}
		if err := json.Unmarshal([]byte(data), &logEntry); err == nil {
			logs = append(logs, logEntry)
		}
	}

	return logs, nil
}
