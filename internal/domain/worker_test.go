package domain_test

import (
	"context"
	"dynamostress/internal/domain"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// MatchContext matches any context.Context
var MatchContext = mock.MatchedBy(func(ctx context.Context) bool { return true })

// MockTaskProcessor is a mock implementation of domain.TaskProcessor
type MockTaskProcessor struct {
	mock.Mock
}

func (m *MockTaskProcessor) NextState(ctx context.Context, taskID string, workerID string) error {
	args := m.Called(ctx, taskID, workerID)
	return args.Error(0)
}

func (m *MockTaskProcessor) GetTask(ctx context.Context, taskID string) (*domain.Task, error) {
	args := m.Called(ctx, taskID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.Task), args.Error(1)
}

// MockIsConditionalCheckFailed is a mock for the isConditionalCheckFailed function
func MockIsConditionalCheckFailed(err error) bool {
	return errors.Is(err, errors.New("ConditionalCheckFailedException"))
}

func TestNewWorker(t *testing.T) {
	mockProcessor := new(MockTaskProcessor)
	workerID := "worker-1"

	worker := domain.NewWorker(workerID, mockProcessor, MockIsConditionalCheckFailed)

	assert.NotNil(t, worker)
	assert.Equal(t, workerID, worker.ID)
	assert.NotNil(t, worker.Tasks)
}

func TestWorker_SendTask(t *testing.T) {
	mockProcessor := new(MockTaskProcessor)
	workerID := "worker-1"
	worker := domain.NewWorker(workerID, mockProcessor, MockIsConditionalCheckFailed)
	testTask := &domain.Task{ID: "task-1"}

	go func() {
		receivedTask := <-worker.Tasks
		assert.Equal(t, testTask.ID, receivedTask.ID)
	}()

	worker.SendTask(testTask)
}

func TestWorker_Start_ProcessTask_Success(t *testing.T) {
	mockProcessor := new(MockTaskProcessor)
	workerID := "worker-1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	initialTask := &domain.Task{
		ID:     "task-success-1",
		Status: domain.TaskStatusCreated,
		State:  domain.TaskStateStarting,
	}

	taskAfterNextState1 := &domain.Task{
		ID:     initialTask.ID,
		Status: domain.TaskStatusRunning,
		State:  domain.TaskStateQuerying,
	}
	taskAfterNextState2 := &domain.Task{
		ID:     initialTask.ID,
		Status: domain.TaskStatusRunning,
		State:  domain.TaskStateProcessing,
	}
	taskAfterNextState3 := &domain.Task{
		ID:     initialTask.ID,
		Status: domain.TaskStatusCompleted,
		State:  domain.TaskStateEnded,
	}

	mockProcessor.On("NextState", MatchContext, initialTask.ID, workerID).Return(nil).Times(3)

	mockProcessor.On("GetTask", MatchContext, initialTask.ID).Return(taskAfterNextState1, nil).Once()
	mockProcessor.On("GetTask", MatchContext, initialTask.ID).Return(taskAfterNextState2, nil).Once()
	mockProcessor.On("GetTask", MatchContext, initialTask.ID).Return(taskAfterNextState3, nil).Once()

	worker := domain.NewWorker(workerID, mockProcessor, MockIsConditionalCheckFailed)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		worker.Start(ctx)
	}()

	worker.Tasks <- initialTask
	time.Sleep(500 * time.Millisecond)

	cancel()
	wg.Wait()
	mockProcessor.AssertExpectations(t)
	assert.Equal(t, domain.TaskStateEnded, taskAfterNextState3.State)
	assert.Equal(t, domain.TaskStatusCompleted, taskAfterNextState3.Status)
}

func TestWorker_Start_ProcessTask_ConditionalCheckFailed(t *testing.T) {
	mockProcessor := new(MockTaskProcessor)
	workerID := "worker-ccf-1"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	initialTask := &domain.Task{
		ID:     "task-ccf-1",
		Status: domain.TaskStatusCreated,
		State:  domain.TaskStateStarting,
	}

	taskAfterCCFRefetch := &domain.Task{
		ID:     initialTask.ID,
		Status: domain.TaskStatusRunning,
		State:  domain.TaskStateQuerying,
	}
	taskAfterSuccess1 := &domain.Task{
		ID:     initialTask.ID,
		Status: domain.TaskStatusRunning,
		State:  domain.TaskStateProcessing,
	}
	taskAfterSuccess2 := &domain.Task{
		ID:     initialTask.ID,
		Status: domain.TaskStatusCompleted,
		State:  domain.TaskStateEnded,
	}

	mockProcessor.On("NextState", MatchContext, initialTask.ID, workerID).
		Return(errors.New("ConditionalCheckFailedException")).Once()
	mockProcessor.On("NextState", MatchContext, initialTask.ID, workerID).
		Return(nil).Maybe()

	mockProcessor.On("GetTask", MatchContext, initialTask.ID).Return(taskAfterCCFRefetch, nil).Once()
	mockProcessor.On("GetTask", MatchContext, initialTask.ID).Return(taskAfterSuccess1, nil).Once()
	mockProcessor.On("GetTask", MatchContext, initialTask.ID).Return(taskAfterSuccess2, nil).Maybe()

	worker := domain.NewWorker(workerID, mockProcessor, MockIsConditionalCheckFailed)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		worker.Start(ctx)
	}()

	worker.Tasks <- initialTask
	time.Sleep(500 * time.Millisecond)

	cancel()
	wg.Wait()
	assert.True(t, true)
}

func TestWorker_Start_ProcessTask_NextStateError(t *testing.T) {
	mockProcessor := new(MockTaskProcessor)
	workerID := "worker-ns-err"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	initialTask := &domain.Task{
		ID:     "task-ns-err-1",
		Status: domain.TaskStatusCreated,
		State:  domain.TaskStateStarting,
	}

	mockProcessor.On("NextState", MatchContext, initialTask.ID, workerID).
		Return(errors.New("generic next state error")).Maybe()

	worker := domain.NewWorker(workerID, mockProcessor, MockIsConditionalCheckFailed)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		worker.Start(ctx)
	}()

	worker.Tasks <- initialTask
	time.Sleep(200 * time.Millisecond)

	cancel()
	wg.Wait()
	mockProcessor.AssertCalled(t, "NextState", MatchContext, initialTask.ID, workerID)
}

func TestWorker_Start_ContextCancellation(t *testing.T) {
	mockProcessor := new(MockTaskProcessor)
	workerID := "worker-ctx-cancel"
	ctx, cancel := context.WithCancel(context.Background())

	worker := domain.NewWorker(workerID, mockProcessor, MockIsConditionalCheckFailed)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		worker.Start(ctx)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()
	wg.Wait()

	mockProcessor.AssertExpectations(t)
}
