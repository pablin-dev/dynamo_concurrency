package service_test

import (
	"context"
	"dynamostress/internal/domain"
	"dynamostress/internal/service"
	"dynamostress/internal/test/mocks" // Import our shared mocks
	"errors"
	"fmt"
	"testing"
	// "time" // No longer needed for this test file

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MatchContext matches any context.Context
var MatchContext = mock.MatchedBy(func(ctx context.Context) bool { return true })

func TestNewTaskService(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	assert.NotNil(t, svc)
}

func TestTaskService_NextStatus_Success(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	taskID := "task-123"

	mockRepo.On("UpdateTaskStatus", MatchContext, taskID).Return(nil).Once()

	err := svc.NextStatus(context.Background(), taskID)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestTaskService_NextStatus_RepoError(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	taskID := "task-123"
	repoError := errors.New("repository update error")

	mockRepo.On("UpdateTaskStatus", MatchContext, taskID).Return(repoError).Once()

	err := svc.NextStatus(context.Background(), taskID)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), repoError.Error())
	mockRepo.AssertExpectations(t)
}

func TestTaskService_GetTask(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	taskID := "task-get-1"
	expectedTask := &domain.Task{ID: taskID, Status: domain.TaskStatusCreated}

	mockRepo.On("GetTask", MatchContext, taskID).Return(expectedTask, nil).Once()

	task, err := svc.GetTask(context.Background(), taskID)
	assert.NoError(t, err)
	assert.Equal(t, expectedTask, task)
	mockRepo.AssertExpectations(t)
}

func TestTaskService_NextState_Success(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	taskID := "task-state-1"
	workerID := "worker-alpha"

	initialTask := &domain.Task{
		ID:       taskID,
		Status:   domain.TaskStatusCreated,
		State:    domain.TaskStateStarting,
		Version:  1,
		WorkerID: "",
	}

	mockRepo.On("GetTask", MatchContext, taskID).Return(initialTask, nil).Once()

	mockRepo.On("UpdateTaskStateAndStatus", MatchContext, mock.MatchedBy(func(task *domain.Task) bool {
		return task.ID == taskID &&
			task.WorkerID == workerID &&
			task.State == domain.TaskStateQuerying &&
			task.Status == domain.TaskStatusQueue &&
			task.Version == 2
	})).Return(nil).Once()

	err := svc.NextState(context.Background(), taskID, workerID)
	assert.NoError(t, err)
	mockRepo.AssertExpectations(t)
}

func TestTaskService_NextState_TaskNotFound(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	taskID := "task-not-found"
	workerID := "worker-beta"

	mockRepo.On("GetTask", MatchContext, taskID).Return(nil, nil).Once()

	err := svc.NextState(context.Background(), taskID, workerID)
	assert.Error(t, err)
	assert.Equal(t, fmt.Sprintf("task %s not found", taskID), err.Error())
	mockRepo.AssertExpectations(t)
}

func TestTaskService_NextState_InvalidStateTransition(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	taskID := "task-invalid-state"
	workerID := "worker-gamma"

	initialTask := &domain.Task{
		ID:       taskID,
		Status:   domain.TaskStatusCompleted,
		State:    domain.TaskStateEnded,
		Version:  1,
		WorkerID: "some-worker",
	}

	mockRepo.On("GetTask", MatchContext, taskID).Return(initialTask, nil).Once()

	err := svc.NextState(context.Background(), taskID, workerID)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no default next state defined for current State")
	mockRepo.AssertExpectations(t)
	mockRepo.AssertNotCalled(t, "UpdateTaskStateAndStatus", mock.Anything, mock.Anything)
}

func TestTaskService_NextState_RepoUpdateError(t *testing.T) {
	mockRepo := new(mocks.MockTaskRepository)
	cfg := service.Config{}
	svc := service.NewTaskService(mockRepo, cfg)
	taskID := "task-repo-err"
	workerID := "worker-delta"
	repoError := errors.New("optimistic locking failed")

	initialTask := &domain.Task{
		ID:       taskID,
		Status:   domain.TaskStatusCreated,
		State:    domain.TaskStateStarting,
		Version:  1,
		WorkerID: "",
	}

	mockRepo.On("GetTask", MatchContext, taskID).Return(initialTask, nil).Once()
	mockRepo.On("UpdateTaskStateAndStatus", MatchContext, mock.Anything).Return(repoError).Once()

	err := svc.NextState(context.Background(), taskID, workerID)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), repoError.Error())
	mockRepo.AssertExpectations(t)
}

func createTestTask(id string, status domain.TaskStatus, state domain.TaskState, version int) *domain.Task {
	return &domain.Task{
		ID:      id,
		Status:  status,
		State:   state,
		Payload: []byte("test-payload"),
		Version: version,
	}
}

func TestTaskService_NextState_DomainLogicIntegration(t *testing.T) {
	testCases := []struct {
		name               string
		initialTask        *domain.Task
		expectedNextState  domain.TaskState
		expectedNextStatus domain.TaskStatus
		expectError        bool
	}{
		{
			name:               "Starting to Querying/Queue",
			initialTask:        createTestTask("1", domain.TaskStatusCreated, domain.TaskStateStarting, 1),
			expectedNextState:  domain.TaskStateQuerying,
			expectedNextStatus: domain.TaskStatusQueue,
			expectError:        false,
		},
		{
			name:               "Querying to Processing/WaitingResponse",
			initialTask:        createTestTask("2", domain.TaskStatusRunning, domain.TaskStateQuerying, 1),
			expectedNextState:  domain.TaskStateProcessing,
			expectedNextStatus: domain.TaskStatusWaitingResponse,
			expectError:        false,
		},
		{
			name:               "Processing to Ended/WaitingResponse",
			initialTask:        createTestTask("3", domain.TaskStatusRunning, domain.TaskStateProcessing, 1),
			expectedNextState:  domain.TaskStateEnded,
			expectedNextStatus: domain.TaskStatusWaitingResponse,
			expectError:        false,
		},
		{
			name:        "Ended (terminal state) - expect error",
			initialTask: createTestTask("4", domain.TaskStatusCompleted, domain.TaskStateEnded, 1),
			expectError: true,
		},
	}

	for _, tc := range testCases {
		tc := tc // Capture range variable
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := new(mocks.MockTaskRepository)
			cfg := service.Config{}
			svc := service.NewTaskService(mockRepo, cfg)
			workerID := "worker-test"

			initialVersion := tc.initialTask.Version

			mockRepo.On("GetTask", MatchContext, tc.initialTask.ID).Return(tc.initialTask, nil).Once()

			if !tc.expectError {
				mockRepo.On("UpdateTaskStateAndStatus", MatchContext, mock.MatchedBy(func(task *domain.Task) bool {
					return task.ID == tc.initialTask.ID &&
						task.WorkerID == workerID &&
						task.State == tc.expectedNextState &&
						task.Status == tc.expectedNextStatus &&
						task.Version == initialVersion+1
				})).Return(nil).Once()
			}

			err := svc.NextState(context.Background(), tc.initialTask.ID, workerID)

			if tc.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			mockRepo.AssertExpectations(t)
		})
	}
}
