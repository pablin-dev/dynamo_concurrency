package domain

import (
	"fmt"

	"github.com/samber/lo"
)

// Task represents a unit of work that needs to be processed.
// It includes metadata for tracking its state, version for optimistic locking,
// and a payload for any associated data.
type Task struct {
	ID       string
	Status   TaskStatus
	State    TaskState
	Payload  []byte
	Version  int
	WorkerID string
}

// CanTransitionTo checks if the task can legally transition to the next given state.
// It enforces the state machine rules defined in validStateTransitions.
func (t *Task) CanTransitionTo(next TaskState) bool {
	if t.State == TaskStateError || t.State == TaskStateEnded {
		// If current state is Error or Ended, no further transitions are allowed
		// unless specifically defined for handling retries or resets (not currently in scope).
		// An Error state can transition to itself, but no other state.
		return t.State == next
	}

	allowed, ok := validStateTransitions[t.State]
	if !ok {
		return false // Current state has no defined transitions
	}
	return lo.Contains(allowed, next)
}

// Transition attempts to change the task's State to the next given state.
// It returns an error if the transition is not allowed.
func (t *Task) Transition(next TaskState) error {
	if !t.CanTransitionTo(next) {
		return fmt.Errorf("cannot transition task %s State from %s to %s", t.ID, t.State, next)
	}
	t.State = next
	return nil
}

// GetDefaultNextState returns the default next state based on the current task State.
// It returns an error if no default transition is defined or if the current state is terminal.
func (t *Task) GetDefaultNextState() (TaskState, error) {
	allowed, ok := validStateTransitions[t.State]
	if !ok || len(allowed) == 0 {
		return "", fmt.Errorf("no default next state defined for current State %s", t.State)
	}

	// Filter out TaskStateError from default transitions
	// The service layer should explicitly decide to transition to error state
	for _, next := range allowed {
		if next != TaskStateError {
			return next, nil
		}
	}

	return "", fmt.Errorf("no non-error default next state defined for current State %s", t.State)
}

// TaskStatus defines the possible states a task can be in.
type TaskStatus string

const (
	// TaskStatusCreated indicates the task has just been created.
	TaskStatusCreated TaskStatus = "CREATED"
	// TaskStatusQueue indicates the task is waiting to be processed.
	TaskStatusQueue TaskStatus = "QUEUE"
	// TaskStatusRunning indicates the task is currently being processed by a worker.
	TaskStatusRunning TaskStatus = "RUNNING"
	// TaskStatusWaitingResponse indicates the task is waiting for a response from an external system.
	TaskStatusWaitingResponse TaskStatus = "WAITING_RESPONSE"
	// TaskStatusValidatingResponse indicates the task is validating the response from an external system.
	TaskStatusValidatingResponse TaskStatus = "VALIDATING_RESPONSE"
	// TaskStatusCancelled indicates the task has been cancelled.
	TaskStatusCancelled TaskStatus = "CANCELLED"
	// TaskStatusError indicates the task encountered an error during processing.
	TaskStatusError TaskStatus = "ERROR"
	// TaskStatusCompleted indicates the task has finished successfully.
	TaskStatusCompleted TaskStatus = "COMPLETED"
)

var validStatusTransitions = map[TaskStatus][]TaskStatus{
	TaskStatusCreated:            {TaskStatusQueue, TaskStatusError},
	TaskStatusQueue:              {TaskStatusRunning, TaskStatusError},
	TaskStatusRunning:            {TaskStatusWaitingResponse, TaskStatusError},
	TaskStatusWaitingResponse:    {TaskStatusValidatingResponse, TaskStatusError},
	TaskStatusValidatingResponse: {TaskStatusCompleted, TaskStatusError},
	TaskStatusCancelled:          {},
	TaskStatusError:              {TaskStatusQueue}, // Allow retry
	TaskStatusCompleted:          {},
}

// CanStatusTransitionTo checks if the task can legally transition to the next given status.
// It enforces the state machine rules defined in validStatusTransitions.
func (t *Task) CanStatusTransitionTo(next TaskStatus) bool {
	// A completed task cannot transition to any other state
	if t.Status == TaskStatusCompleted {
		return false
	}
	// An error task can only transition to Queue (for retry) or stay in Error
	if t.Status == TaskStatusError {
		return next == TaskStatusQueue || next == TaskStatusError
	}
	// A cancelled task cannot transition to any other state
	if t.Status == TaskStatusCancelled {
		return false
	}

	allowed, ok := validStatusTransitions[t.Status]
	if !ok {
		return false // Current state has no defined transitions
	}
	return lo.Contains(allowed, next)
}

// StatusTransition attempts to change the task's Status to the next given status.
// It returns an error if the transition is not allowed.
func (t *Task) StatusTransition(next TaskStatus) error {
	if !t.CanStatusTransitionTo(next) {
		return fmt.Errorf("cannot transition task %s from %s to %s", t.ID, t.Status, next)
	}
	t.Status = next
	return nil
}

// GetDefaultNextStatus returns the default next status based on the current task status.
// It returns an error if no default transition is defined or if the current status is terminal.
func (t *Task) GetDefaultNextStatus() (TaskStatus, error) {
	allowed, ok := validStatusTransitions[t.Status]
	if !ok || len(allowed) == 0 {
		return "", fmt.Errorf("no default next state defined for current Status %s", t.Status)
	}

	// Filter out TaskStatusError from default transitions
	// The service layer should explicitly decide to transition to error state
	for _, next := range allowed {
		if next != TaskStatusError {
			return next, nil
		}
	}

	return "", fmt.Errorf("no non-error default next state defined for current Status %s", t.Status)
}

// TaskState defines the detailed internal states a task can be in during processing.
type TaskState string

const (
	// TaskStateStarting indicates the task processing has just begun.
	TaskStateStarting TaskState = "STARTING"
	// TaskStateQuerying indicates the task is currently querying external systems.
	TaskStateQuerying TaskState = "QUERYING"
	// TaskStateProcessing indicates the task is actively processing data.
	TaskStateProcessing TaskState = "PROCESSING"
	// TaskStateEnded indicates the task has completed its internal processing steps.
	TaskStateEnded TaskState = "ENDED"
	// TaskStateError indicates an error occurred during the internal processing steps.
	TaskStateError TaskState = "ERROR"
)

var validStateTransitions = map[TaskState][]TaskState{
	TaskStateStarting:   {TaskStateQuerying, TaskStateError},
	TaskStateQuerying:   {TaskStateProcessing, TaskStateError},
	TaskStateProcessing: {TaskStateEnded, TaskStateError},
	TaskStateError:      {},
	TaskStateEnded:      {},
}
