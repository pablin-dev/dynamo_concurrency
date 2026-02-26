package main

import (
	"context"
	"dynamostress/internal/clients"
	"dynamostress/internal/repository"
	"dynamostress/internal/service"
	// No longer need to import "dynamostress/internal/service/workerpool" as the package is simply "service"
	"log"
	"os"
	"os/signal" // For signal handling
	"syscall"   // For signal handling
	"time"
)

const (
	maxRetries = 5
	backoff    = 50 * time.Millisecond

	// Worker pool configuration
	numWorkers    = 3
	fetchInterval = 5 * time.Second // How often to fetch new tasks from the repository
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Setup signal handling for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Configuration
	repositoryConfig := repository.Config{TableName: "JobTable"}
	serviceConfig := service.Config{
		MaxRetries: maxRetries,
		Backoff:    backoff,
	}

	// Initialize dependencies
	dbClient := clients.NewDynamoDBClient(ctx)
	taskRepo := repository.NewTaskRepository(ctx, dbClient, repositoryConfig)
	taskService := service.NewTaskService(taskRepo, serviceConfig)

	// Ensure the table is created
	err := taskRepo.CreateTable(ctx, "JobTable")
	if err != nil {
		log.Fatalf("Failed to ensure table exists: %v", err)
	}

	// Create and start the worker pool
	workerPool := service.NewWorkerPool(numWorkers, taskService, taskRepo, fetchInterval)
	workerPool.Start(ctx)

	log.Println("Scheduler started. Waiting for tasks...")

	// Wait for termination signal
	<-sigChan
	log.Println("Termination signal received. Shutting down...")

	// Graceful shutdown of the worker pool
	workerPool.Stop()
	log.Println("Scheduler shut down gracefully.")
}
