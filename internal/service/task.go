package service

import (
	"context"
	"dynamostress/internal/domain" // Added import for domain package
	"dynamostress/internal/repository"
	"fmt" // Added import
)

type taskService struct {
	repo repository.TaskRepository
	cfg  Config
}

// NewTaskService creates a new TaskService instance.
func NewTaskService(repo repository.TaskRepository, cfg Config) TaskService {
	return &taskService{repo: repo, cfg: cfg}
}

func (s *taskService) NextStatus(ctx context.Context, taskID string) error {
	// Attempt to update the task, using the initial status as a condition
	return s.repo.UpdateTaskStatus(ctx, taskID)
}

func (s *taskService) GetTask(ctx context.Context, taskID string) (*domain.Task, error) {
	return s.repo.GetTask(ctx, taskID)
}

func (s *taskService) NextState(ctx context.Context, taskID string, workerID string) error {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("failed to get task %s: %w", taskID, err)
	}
	if task == nil {
		return fmt.Errorf("task %s not found", taskID)
	}

	task.WorkerID = workerID

	// Transition TaskState
	nextState, err := task.GetDefaultNextState()
	if err != nil {
		return fmt.Errorf("failed to get next state for task %s: %w", taskID, err)
	}
	if err := task.Transition(nextState); err != nil {
		return fmt.Errorf("failed to transition task %s state: %w", taskID, err)
	}

	// Transition TaskStatus
	nextStatus, err := task.GetDefaultNextStatus()
	if err != nil {
		return fmt.Errorf("failed to get next status for task %s: %w", taskID, err)
	}
	if err := task.StatusTransition(nextStatus); err != nil {
		return fmt.Errorf("failed to transition task %s status: %w", taskID, err)
	}

	task.Version++ // Increment version for optimistic locking
	return s.repo.UpdateTaskStateAndStatus(ctx, task)
}
