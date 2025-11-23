package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	httpSwagger "github.com/swaggo/http-swagger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	pb "github.com/sudoth/grpc/api"
	applogger "github.com/sudoth/grpc/internal/logger"
	"github.com/sudoth/grpc/internal/middleware"
	"github.com/sudoth/grpc/internal/models"
	"github.com/sudoth/grpc/internal/repository"
	"github.com/sudoth/grpc/internal/service"
)

func main() {
	grpcPort := flag.Int("grpc-port", 50051, "gRPC server port")
	httpPort := flag.Int("http-port", 8080, "HTTP gateway port")

	postgresDSN := flag.String("postgres-dsn",
		"host=postgres user=blog_user password=blog_password dbname=blog port=5432 sslmode=disable",
		"PostgreSQL DSN")
	redisAddr := flag.String("redis-addr", "redis:6379", "Redis address")
	flag.Parse()

	// Инициализируем логгер
	if err := applogger.Init(); err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer applogger.Log.Sync()

	// Инициализируем базы данных
	db := initPostgres(*postgresDSN)
	redisClient := initRedis(*redisAddr)

	// Создаем репозитории
	postgresRepo := repository.NewPostgresRepository(db)
	redisRepo := repository.NewRedisRepository(redisClient)

	// Создаем сервис с зависимостями
	blogService := service.NewBlogService(postgresRepo, redisRepo)

	go startGRPCServer(*grpcPort, blogService)
	startHTTPGateway(*grpcPort, *httpPort)
}

// Инициализация Postgres
func initPostgres(dsn string) *gorm.DB {
	var db *gorm.DB
	var err error

	log.Printf("Connecting to PostgreSQL with DSN: %s", dsn)

	// Пытаемся подключиться с ретраями
	for i := 0; i < 10; i++ {
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
			Logger: gormlogger.Default.LogMode(gormlogger.Info),
		})
		if err == nil {
			break
		}
		log.Printf("Failed to connect to PostgreSQL (attempt %d): %v", i+1, err)
		time.Sleep(2 * time.Second)
	}

	if err != nil {
		log.Fatalf("Failed to connect to PostgreSQL after retries: %v", err)
	}

	log.Println("Successfully connected to PostgreSQL")

	// Cоздаем таблицы
	if err := db.AutoMigrate(&models.Author{}, &models.Post{}); err != nil {
		log.Fatalf("Failed to auto-migrate database: %v", err)
	}

	log.Println("Database tables migrated successfully")

	// Создаем тестовые данные если таблицы пустые
	createTestData(db)

	return db
}

// Инициализация Redis
func initRedis(addr string) *redis.Client {
	log.Printf("Connecting to Redis at: %s", addr)

	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     "", // no password set
		DB:           0,  // use default DB
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
	})

	// Проверяем подключение
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}

	log.Println("Successfully connected to Redis")
	return client
}

// Создание тестовых данных
func createTestData(db *gorm.DB) {
	var count int64
	db.Model(&models.Post{}).Count(&count)

	if count == 0 {
		log.Println("Creating test data...")

		// Создаем тестовых авторов
		authors := []models.Author{
			{
				ID:        uuid.New().String(),
				Nickname:  "alice",
				AvatarURL: "https://avatarochki.gov/150?img=1",
			},
			{
				ID:        uuid.New().String(),
				Nickname:  "bob",
				AvatarURL: "https://avatarochki.gov/150?img=2",
			},
		}

		for _, author := range authors {
			if err := db.FirstOrCreate(&author, "id = ?", author.ID).Error; err != nil {
				log.Printf("Failed to create author %s: %v", author.ID, err)
			}
		}

		// Создаем тестовые посты
		posts := []models.Post{
			{
				ID:       uuid.New().String(),
				AuthorID: authors[0].ID,
				Body:     "Первый пост в блоге от алисы",
			},
			{
				ID:       uuid.New().String(),
				AuthorID: authors[1].ID,
				Body:     "Первый пост в блоге от боба",
			},
			{
				ID:       uuid.New().String(),
				AuthorID: authors[0].ID,
				Body:     "Второй пост в блоге от алисы",
			},
		}

		for _, post := range posts {
			if err := db.FirstOrCreate(&post, "id = ?", post.ID).Error; err != nil {
				log.Printf("Failed to create post %s: %v", post.ID, err)
			}
		}

		log.Println("Test data created successfully")
	}
}

// gRPC сервер
func startGRPCServer(port int, blogService *service.BlogService) {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	s := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			middleware.LoggingInterceptor, // Логирование gRPC запросов в консоль
			middleware.MetricsInterceptor, // Сбор метрик Prometheus
		),
	)
	pb.RegisterBlogServiceServer(s, blogService)

	reflection.Register(s)

	log.Printf("gRPC server listening on :%d", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

// HTTP Gateway + Swagger
func startHTTPGateway(grpcPort, httpPort int) {
	ctx := context.Background()

	// Создаем mux с кастомным метаданными
	mux := runtime.NewServeMux(
		runtime.WithMetadata(func(ctx context.Context, req *http.Request) metadata.MD {
			md := metadata.MD{}

			// Явно передаем заголовок x-user-id в gRPC метаданные
			if userID := req.Header.Get("x-user-id"); userID != "" {
				md.Set("x-user-id", userID)
			}
			if userID := req.Header.Get("X-User-ID"); userID != "" {
				md.Set("x-user-id", userID)
			}

			return md
		}),
	)

	opts := []grpc.DialOption{grpc.WithInsecure()}

	grpcEndpoint := fmt.Sprintf("blog-service:%d", grpcPort)
	if os.Getenv("DOCKER_ENV") == "" {
		grpcEndpoint = fmt.Sprintf("localhost:%d", grpcPort)
	}

	// Прокси для REST-запросов через gRPC Gateway
	err := pb.RegisterBlogServiceHandlerFromEndpoint(ctx, mux, grpcEndpoint, opts)
	if err != nil {
		log.Fatalf("Failed to start HTTP gateway: %v", err)
	}

	mainMux := http.NewServeMux()
	mainMux.Handle("/", mux)

	// Swagger UI
	mainMux.Handle("/swagger/", httpSwagger.Handler(
		httpSwagger.URL(fmt.Sprintf("http://localhost:%d/swagger/doc.json", httpPort)),
	))

	// Метрики Prometheus
	mainMux.Handle("/metrics", promhttp.Handler())

	// Сам swagger.json
	mainMux.HandleFunc("/swagger/doc.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./api/blog.swagger.json")
	})

	addr := fmt.Sprintf(":%d", httpPort)
	log.Printf("HTTP gateway listening on %s", addr)
	log.Printf("Swagger UI available at http://localhost:%d/swagger/index.html", httpPort)
	log.Printf("Metrics available at http://localhost:%d/metrics", httpPort)

	if err := http.ListenAndServe(addr, mainMux); err != nil {
		log.Fatalf("HTTP server failed: %v", err)
	}
}
