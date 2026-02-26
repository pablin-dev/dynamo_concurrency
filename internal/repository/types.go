package repository

import (
	"context"
	"dynamostress/internal/domain"
)

// TaskRepository defines the interface for interacting with task storage.
type TaskRepository interface {
	CreateTask(ctx context.Context, task *domain.Task) error
	GetTask(ctx context.Context, id string) (*domain.Task, error)
	UpdateTaskStatus(ctx context.Context, id string) error
	DeleteTask(ctx context.Context, id string) error
	CreateTable(ctx context.Context, tableName string) error
	GetTasksByStatus(ctx context.Context, status domain.TaskStatus) ([]*domain.Task, error)
	UpdateTaskStateAndStatus(ctx context.Context, task *domain.Task) error
}
