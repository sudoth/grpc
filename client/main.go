package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	pb "github.com/sudoth/grpc/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const (
	grpcAddr = "blog-service:50051"
	timeout  = 5 * time.Second
)

type stats struct {
	success atomic.Int64
	failed  atomic.Int64
	totalMs atomic.Int64
}

func main() {
	rand.Seed(time.Now().UnixNano())

	conn, err := grpc.Dial(grpcAddr, grpc.WithInsecure())
	if err != nil {
		log.Fatalf("failed to connect to grpc: %v", err)
	}
	defer conn.Close()

	client := pb.NewBlogServiceClient(conn)

	fmt.Println("Create posts:")
	createStats := runCreatePosts(client)
	printStats(createStats)

	fmt.Println("\nGet posts:")
	getStats := runGetPosts(client)
	printStats(getStats)
}

func runCreatePosts(client pb.BlogServiceClient) *stats {
	var wg sync.WaitGroup
	st := &stats{}

	workers := 100
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()

			start := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()

			ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", fmt.Sprintf("user-%d", i))

			_, err := client.CreatePost(ctx, &pb.CreatePostRequest{
				Body: fmt.Sprintf("post from goroutine %d", i),
			})

			elapsed := time.Since(start).Milliseconds()

			if err != nil {
				st.failed.Add(1)
				return
			}

			st.success.Add(1)
			st.totalMs.Add(elapsed)
		}(i)
	}

	wg.Wait()
	return st
}

func runGetPosts(client pb.BlogServiceClient) *stats {
	var wg sync.WaitGroup
	st := &stats{}

	workers := 1000
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()

			limit := int32(rand.Intn(20))
			offset := int32(rand.Intn(50))

			start := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()

			ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", "load-tester")

			_, err := client.GetPosts(ctx, &pb.GetPostsRequest{
				Limit:  limit,
				Offset: offset,
			})

			elapsed := time.Since(start).Milliseconds()

			if err != nil {
				st.failed.Add(1)
				return
			}

			st.success.Add(1)
			st.totalMs.Add(elapsed)
		}()
	}

	wg.Wait()
	return st
}

func printStats(s *stats) {
	success := s.success.Load()
	failed := s.failed.Load()
	total := success + failed

	var avg int64
	if success > 0 {
		avg = s.totalMs.Load() / success
	}

	successRate := float64(0)
	if total > 0 {
		successRate = float64(success) * 100 / float64(total)
	}

	fmt.Printf("Total requests: %d\n", total)
	fmt.Printf("Success:        %d\n", success)
	fmt.Printf("Failed:         %d\n", failed)
	fmt.Printf("Success rate:   %.2f%%\n", successRate)
	fmt.Printf("Avg latency:    %d ms\n", avg)
}
