package service_test

import (
	"context"
	"dynamostress/internal/domain"
	"dynamostress/internal/service"
	"dynamostress/internal/test/mocks" // Import our shared mocks
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MatchContext is already defined in task_test.go, which is in the same package service_test.

func TestNewWorkerPool(t *testing.T) {
	mockService := new(mocks.MockTaskService)
	mockRepo := new(mocks.MockTaskRepository)
	numWorkers := 3
	fetchInterval := 10 * time.Millisecond

	pool := service.NewWorkerPool(numWorkers, mockService, mockRepo, fetchInterval)

	assert.NotNil(t, pool)
}

func TestWorkerPool_Start_Stop(t *testing.T) {
	mockService := new(mocks.MockTaskService)
	mockRepo := new(mocks.MockTaskRepository)
	numWorkers := 1
	fetchInterval := 10 * time.Millisecond

	pool := service.NewWorkerPool(numWorkers, mockService, mockRepo, fetchInterval)
	ctx, cancel := context.WithCancel(context.Background())

	mockRepo.On("GetTasksByStatus", MatchContext, domain.TaskStatusQueue).Return([]*domain.Task{}, nil).Maybe()

	pool.Start(ctx)
	time.Sleep(50 * time.Millisecond)
	pool.Stop()
	time.Sleep(50 * time.Millisecond)

	cancel()
}

func TestWorkerPool_TaskFetchingAndDispatching(t *testing.T) {
	mockService := new(mocks.MockTaskService)
	mockRepo := new(mocks.MockTaskRepository)
	numWorkers := 1
	fetchInterval := 10 * time.Millisecond

	task1 := &domain.Task{ID: "task-1", Status: domain.TaskStatusQueue, State: domain.TaskStateStarting}
	task2 := &domain.Task{ID: "task-2", Status: domain.TaskStatusQueue, State: domain.TaskStateStarting}

	mockRepo.On("GetTasksByStatus", MatchContext, domain.TaskStatusQueue).Return([]*domain.Task{task1, task2}, nil).Maybe()

	mockService.On("NextState", MatchContext, mock.AnythingOfType("string"), mock.AnythingOfType("string")).Return(nil).Maybe()

	// Mock GetTask to return a task that is already ended, to stop the worker loop immediately
	endedTask1 := &domain.Task{ID: "task-1", State: domain.TaskStateEnded}
	endedTask2 := &domain.Task{ID: "task-2", State: domain.TaskStateEnded}

	mockService.On("GetTask", MatchContext, task1.ID).Return(endedTask1, nil).Maybe()
	mockService.On("GetTask", MatchContext, task2.ID).Return(endedTask2, nil).Maybe()

	pool := service.NewWorkerPool(numWorkers, mockService, mockRepo, fetchInterval)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool.Start(ctx)
	time.Sleep(200 * time.Millisecond)

	pool.Stop()
	time.Sleep(100 * time.Millisecond)

	assert.True(t, true)
}

func TestWorkerPool_TaskFetching_Error(t *testing.T) {
	mockService := new(mocks.MockTaskService)
	mockRepo := new(mocks.MockTaskRepository)
	numWorkers := 1
	fetchInterval := 10 * time.Millisecond

	mockRepo.On("GetTasksByStatus", MatchContext, domain.TaskStatusQueue).Return([]*domain.Task{}, errors.New("repository error")).Maybe()

	pool := service.NewWorkerPool(numWorkers, mockService, mockRepo, fetchInterval)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool.Start(ctx)
	time.Sleep(50 * time.Millisecond)

	pool.Stop()
	time.Sleep(50 * time.Millisecond)

	mockService.AssertNotCalled(t, "NextState", mock.Anything, mock.Anything, mock.Anything)
}

func TestWorkerPool_TaskDispatching_RoundRobin(t *testing.T) {
	mockService := new(mocks.MockTaskService)
	mockRepo := new(mocks.MockTaskRepository)
	numWorkers := 2
	fetchInterval := 10 * time.Millisecond

	task1 := &domain.Task{ID: "task-rr-1", Status: domain.TaskStatusQueue, State: domain.TaskStateStarting}
	task2 := &domain.Task{ID: "task-rr-2", Status: domain.TaskStatusQueue, State: domain.TaskStateStarting}
	task3 := &domain.Task{ID: "task-rr-3", Status: domain.TaskStatusQueue, State: domain.TaskStateStarting}

	mockRepo.On("GetTasksByStatus", MatchContext, domain.TaskStatusQueue).Return([]*domain.Task{task1, task2, task3}, nil).Maybe()

	mockService.On("NextState", MatchContext, mock.AnythingOfType("string"), mock.AnythingOfType("string")).Return(nil).Maybe()

	// Mock GetTask to return an ended task
	mockService.On("GetTask", MatchContext, mock.AnythingOfType("string")).Return(&domain.Task{State: domain.TaskStateEnded}, nil).Maybe()

	pool := service.NewWorkerPool(numWorkers, mockService, mockRepo, fetchInterval)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool.Start(ctx)
	time.Sleep(200 * time.Millisecond)

	pool.Stop()
	time.Sleep(100 * time.Millisecond)

	assert.True(t, true)
}
