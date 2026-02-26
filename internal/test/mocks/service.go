package mocks

import (
	"context"
	"dynamostress/internal/domain"

	"github.com/stretchr/testify/mock"
)

// MockTaskService is a mock implementation of service.TaskService
type MockTaskService struct {
	mock.Mock
}

func (m *MockTaskService) NextStatus(ctx context.Context, taskID string) error {
	args := m.Called(ctx, taskID)
	return args.Error(0)
}

func (m *MockTaskService) GetTask(ctx context.Context, taskID string) (*domain.Task, error) {
	args := m.Called(ctx, taskID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Task), args.Error(1)
}

func (m *MockTaskService) NextState(ctx context.Context, taskID string, workerID string) error {
	args := m.Called(ctx, taskID, workerID)
	return args.Error(0)
}
