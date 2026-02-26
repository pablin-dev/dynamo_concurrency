package service

import (
	"context"
	"dynamostress/internal/domain" // Added import for domain package
	"time"
)

// Config holds configuration parameters for the task service.
type Config struct {
	MaxRetries int
	Backoff    time.Duration
}

// TaskService defines the interface for managing tasks.
type TaskService interface {
	NextStatus(ctx context.Context, taskID string) error
	GetTask(ctx context.Context, taskID string) (*domain.Task, error)
	NextState(ctx context.Context, taskID string, workerID string) error
}
