package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	httpSwagger "github.com/swaggo/http-swagger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	pb "github.com/sudoth/grpc/api"
	"github.com/sudoth/grpc/internal/service"
)

func main() {
	grpcPort := flag.Int("grpc-port", 50051, "gRPC server port")
	httpPort := flag.Int("http-port", 8080, "HTTP gateway port")
	flag.Parse()

	go startGRPCServer(*grpcPort)
	startHTTPGateway(*grpcPort, *httpPort)
}

// -------------------------------
// gRPC сервер
// -------------------------------
func startGRPCServer(port int) {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	s := grpc.NewServer()
	pb.RegisterBlogServiceServer(s, service.NewBlogService())

	// Добавим рефлексию (удобно для grpcui и отладки)
	reflection.Register(s)

	log.Printf("gRPC server listening on :%d", port)
	if err := s.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

// -------------------------------
// HTTP Gateway + Swagger
// -------------------------------
func startHTTPGateway(grpcPort, httpPort int) {
	ctx := context.Background()
	mux := runtime.NewServeMux()
	opts := []grpc.DialOption{grpc.WithInsecure()}

	// Прокси для REST-запросов через gRPC Gateway
	err := pb.RegisterBlogServiceHandlerFromEndpoint(ctx, mux, fmt.Sprintf("localhost:%d", grpcPort), opts)
	if err != nil {
		log.Fatalf("Failed to start HTTP gateway: %v", err)
	}

	muxSwagger := http.NewServeMux()
	muxSwagger.Handle("/", mux)

	// Swagger UI
	muxSwagger.Handle("/swagger/", httpSwagger.Handler(
		httpSwagger.URL("http://localhost:8080/swagger/doc.json"),
	))

	// Сам swagger.json
	muxSwagger.HandleFunc("/swagger/doc.json", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./api/blog.swagger.json")
	})

	addr := fmt.Sprintf(":%d", httpPort)
	log.Printf("HTTP gateway listening on %s", addr)
	log.Printf("Swagger UI available at http://localhost:%d/swagger/index.html", httpPort)

	if err := http.ListenAndServe(addr, muxSwagger); err != nil {
		log.Fatalf("HTTP server failed: %v", err)
	}
}
