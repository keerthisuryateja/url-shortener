package main

import (
	"bufio"
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"url-shortener/api"
	"url-shortener/core"
	"url-shortener/db"
	"url-shortener/grpc"
)

func main() {
	log.Println("Initializing system node...")

	loadEnv(".env")

	nodeIDStr := getEnv("NODE_ID", "1")
	nodeID, err := strconv.Atoi(nodeIDStr)
	if err != nil {
		log.Fatalf("Invalid NODE_ID: %v", err)
	}

	httpPort := getEnv("HTTP_PORT", ":8080")
	grpcPort := getEnv("GRPC_PORT", ":50051")
	dbURL := getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/node1?sslmode=disable")
	schemaPath := getEnv("SCHEMA_PATH", "db/schema.sql")
	peersConfig := getEnv("PEERS", "")

	peers := make(map[int]string)
	if peersConfig != "" {
		peerItems := strings.Split(peersConfig, ",")
		for _, item := range peerItems {
			parts := strings.SplitN(item, "=", 2)
			if len(parts) == 2 {
				pID, err := strconv.Atoi(parts[0])
				if err == nil {
					peers[pID] = parts[1]
				}
			}
		}
	}

	log.Printf("Node configured. ID: %d | HTTP: %s | gRPC: %s", nodeID, httpPort, grpcPort)

	database, err := db.ConnectWithRetry(dbURL, 10)
	if err != nil {
		log.Fatalf("Database connection failed: %v", err)
	}
	defer database.Close()

	if err = database.InitializeSchema(schemaPath); err != nil {
		log.Fatalf("Schema initialization failed: %v", err)
	}

	cm := core.NewClusterManager(nodeID, "app-node-"+nodeIDStr+grpcPort, peers)

	rootCtx, rootCancel := context.WithCancel(context.Background())
	defer rootCancel()

	// Start gRPC server for replication and node ping checks
	grpcServer := grpc.NewReplicatorServer(database, cm)
	go grpc.StartGRPCServer(grpcPort, grpcServer)

	// Startup delay to allow other nodes to settle before initiating leader election
	time.Sleep(1 * time.Second)
	grpc.StartHeartbeatLoop(cm, 2*time.Second)

	hCtx := &api.HandlerContext{
		DB: database,
		CM: cm,
	}
	router := api.SetupRouter(rootCtx, hCtx)

	httpServer := &http.Server{
		Addr:    httpPort,
		Handler: router,
	}

	go func() {
		log.Printf("HTTP Web Server running on %s", httpPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP listener crashed: %v", err)
		}
	}()

	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, syscall.SIGINT, syscall.SIGTERM)

	sig := <-shutdownChan
	log.Printf("Received system signal %v. Shutting down gracefully...", sig)

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP shutdown error: %v", err)
	}

	rootCancel() // Terminate background analytics channel workers
	log.Println("Node shut down successfully.")
}

func loadEnv(filepath string) {
	file, err := os.Open(filepath)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		val = strings.Trim(val, `"'`)
		if os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}

func getEnv(key, defaultVal string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return defaultVal
}

