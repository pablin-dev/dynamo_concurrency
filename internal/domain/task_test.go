package domain_test

import (
	"dynamostress/internal/domain"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTask_CanTransitionTo(t *testing.T) {
	tests := []struct {
		name         string
		initialState domain.TaskStatus
		nextState    domain.TaskStatus
		expected     bool
	}{
		{
			name:         "Created to Queue (Valid)",
			initialState: domain.TaskStatusCreated,
			nextState:    domain.TaskStatusQueue,
			expected:     true,
		},
		{
			name:         "Created to Running (Invalid)",
			initialState: domain.TaskStatusCreated,
			nextState:    domain.TaskStatusRunning,
			expected:     false,
		},
		{
			name:         "Queue to Running (Valid)",
			initialState: domain.TaskStatusQueue,
			nextState:    domain.TaskStatusRunning,
			expected:     true,
		},
		{
			name:         "Queue to Error (Valid)",
			initialState: domain.TaskStatusQueue,
			nextState:    domain.TaskStatusError,
			expected:     true,
		},
		{
			name:         "Queue to Completed (Invalid)",
			initialState: domain.TaskStatusQueue,
			nextState:    domain.TaskStatusCompleted,
			expected:     false,
		},
		{
			name:         "Running to WaitingResponse (Valid)",
			initialState: domain.TaskStatusRunning,
			nextState:    domain.TaskStatusWaitingResponse,
			expected:     true,
		},
		{
			name:         "Running to Error (Valid)",
			initialState: domain.TaskStatusRunning,
			nextState:    domain.TaskStatusError,
			expected:     true,
		},
		{
			name:         "Running to Queue (Invalid)",
			initialState: domain.TaskStatusRunning,
			nextState:    domain.TaskStatusQueue,
			expected:     false,
		},
		{
			name:         "WaitingResponse to ValidatingResponse (Valid)",
			initialState: domain.TaskStatusWaitingResponse,
			nextState:    domain.TaskStatusValidatingResponse,
			expected:     true,
		},
		{
			name:         "WaitingResponse to Error (Valid)",
			initialState: domain.TaskStatusWaitingResponse,
			nextState:    domain.TaskStatusError,
			expected:     true,
		},
		{
			name:         "ValidatingResponse to Completed (Valid)",
			initialState: domain.TaskStatusValidatingResponse,
			nextState:    domain.TaskStatusCompleted,
			expected:     true,
		},
		{
			name:         "ValidatingResponse to Error (Valid)",
			initialState: domain.TaskStatusValidatingResponse,
			nextState:    domain.TaskStatusError,
			expected:     true,
		},
		{
			name:         "Error to Queue (Valid)",
			initialState: domain.TaskStatusError,
			nextState:    domain.TaskStatusQueue,
			expected:     true,
		},
		{
			name:         "Completed to any (Invalid)",
			initialState: domain.TaskStatusCompleted,
			nextState:    domain.TaskStatusQueue,
			expected:     false,
		},
		{
			name:         "Error from Created (Invalid, special rule)",
			initialState: domain.TaskStatusCreated,
			nextState:    domain.TaskStatusError,
			expected:     true, // ERROR can be transitioned from CREATED according to validStatusTransitions
		},
		{
			name:         "Error from Completed (Invalid, special rule)",
			initialState: domain.TaskStatusCompleted,
			nextState:    domain.TaskStatusError,
			expected:     false, // Completed is terminal, even for ERROR
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &domain.Task{Status: tt.initialState}
			assert.Equal(t, tt.expected, task.CanStatusTransitionTo(tt.nextState), fmt.Sprintf("Expected %v for transition from %s to %s", tt.expected, tt.initialState, tt.nextState))
		})
	}
}

func TestTask_Transition(t *testing.T) {
	tests := []struct {
		name           string
		initialState   domain.TaskStatus
		nextState      domain.TaskStatus
		expectedErr    bool
		expectedStatus domain.TaskStatus
	}{
		{
			name:           "Created to Queue (Valid)",
			initialState:   domain.TaskStatusCreated,
			nextState:      domain.TaskStatusQueue,
			expectedErr:    false,
			expectedStatus: domain.TaskStatusQueue,
		},
		{
			name:           "Queue to Running (Valid)",
			initialState:   domain.TaskStatusQueue,
			nextState:      domain.TaskStatusRunning,
			expectedErr:    false,
			expectedStatus: domain.TaskStatusRunning,
		},
		{
			name:           "Running to Error (Valid)",
			initialState:   domain.TaskStatusRunning,
			nextState:      domain.TaskStatusError,
			expectedErr:    false,
			expectedStatus: domain.TaskStatusError,
		},
		{
			name:           "Error to Queue (Valid)",
			initialState:   domain.TaskStatusError,
			nextState:      domain.TaskStatusQueue,
			expectedErr:    false,
			expectedStatus: domain.TaskStatusQueue,
		},
		{
			name:           "Created to Running (Invalid)",
			initialState:   domain.TaskStatusCreated,
			nextState:      domain.TaskStatusRunning,
			expectedErr:    true,
			expectedStatus: domain.TaskStatusCreated, // Should remain unchanged
		},
		{
			name:           "Completed to Queue (Invalid)",
			initialState:   domain.TaskStatusCompleted,
			nextState:      domain.TaskStatusQueue,
			expectedErr:    true,
			expectedStatus: domain.TaskStatusCompleted, // Should remain unchanged
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &domain.Task{
				ID:      "test-id", // Use a dummy ID
				Status:  tt.initialState,
				Payload: []byte("test-payload"),
			}
			err := task.StatusTransition(tt.nextState)

			if tt.expectedErr {
				assert.Error(t, err, "Expected an error but got none")
			} else {
				assert.NoError(t, err, "Expected no error but got one")
				assert.Equal(t, tt.expectedStatus, task.Status, "Task status did not transition as expected")
			}
			// If error is expected, status should not change
			if tt.expectedErr {
				assert.Equal(t, tt.initialState, task.Status, "Task status should not change on invalid transition")
			}
		})
	}
}

func TestTask_CanStateTransitionTo(t *testing.T) {
	tests := []struct {
		name         string
		initialState domain.TaskState
		nextState    domain.TaskState
		expected     bool
	}{
		{
			name:         "Starting to Querying (Valid)",
			initialState: domain.TaskStateStarting,
			nextState:    domain.TaskStateQuerying,
			expected:     true,
		},
		{
			name:         "Starting to Error (Valid)",
			initialState: domain.TaskStateStarting,
			nextState:    domain.TaskStateError,
			expected:     true,
		},
		{
			name:         "Starting to Processing (Invalid)",
			initialState: domain.TaskStateStarting,
			nextState:    domain.TaskStateProcessing,
			expected:     false,
		},
		{
			name:         "Querying to Processing (Valid)",
			initialState: domain.TaskStateQuerying,
			nextState:    domain.TaskStateProcessing,
			expected:     true,
		},
		{
			name:         "Querying to Error (Valid)",
			initialState: domain.TaskStateQuerying,
			nextState:    domain.TaskStateError,
			expected:     true,
		},
		{
			name:         "Processing to Ended (Valid)",
			initialState: domain.TaskStateProcessing,
			nextState:    domain.TaskStateEnded,
			expected:     true,
		},
		{
			name:         "Processing to Error (Valid)",
			initialState: domain.TaskStateProcessing,
			nextState:    domain.TaskStateError,
			expected:     true,
		},
		{
			name:         "Ended to any (Invalid)",
			initialState: domain.TaskStateEnded,
			nextState:    domain.TaskStateStarting,
			expected:     false,
		},
		{
			name:         "Error to itself (Valid)",
			initialState: domain.TaskStateError,
			nextState:    domain.TaskStateError,
			expected:     true,
		},
		{
			name:         "Error to Starting (Invalid)",
			initialState: domain.TaskStateError,
			nextState:    domain.TaskStateStarting,
			expected:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &domain.Task{State: tt.initialState}
			assert.Equal(t, tt.expected, task.CanTransitionTo(tt.nextState), fmt.Sprintf("Expected %v for transition from %s to %s", tt.expected, tt.initialState, tt.nextState))
		})
	}
}

func TestTask_StateTransition(t *testing.T) {
	tests := []struct {
		name          string
		initialState  domain.TaskState
		nextState     domain.TaskState
		expectedErr   bool
		expectedState domain.TaskState
	}{
		{
			name:          "Starting to Querying (Valid)",
			initialState:  domain.TaskStateStarting,
			nextState:     domain.TaskStateQuerying,
			expectedErr:   false,
			expectedState: domain.TaskStateQuerying,
		},
		{
			name:          "Querying to Processing (Valid)",
			initialState:  domain.TaskStateQuerying,
			nextState:     domain.TaskStateProcessing,
			expectedErr:   false,
			expectedState: domain.TaskStateProcessing,
		},
		{
			name:          "Processing to Ended (Valid)",
			initialState:  domain.TaskStateProcessing,
			nextState:     domain.TaskStateEnded,
			expectedErr:   false,
			expectedState: domain.TaskStateEnded,
		},
		{
			name:          "Processing to Error (Valid)",
			initialState:  domain.TaskStateProcessing,
			nextState:     domain.TaskStateError,
			expectedErr:   false,
			expectedState: domain.TaskStateError,
		},
		{
			name:          "Ended to Starting (Invalid)",
			initialState:  domain.TaskStateEnded,
			nextState:     domain.TaskStateStarting,
			expectedErr:   true,
			expectedState: domain.TaskStateEnded, // Should remain unchanged
		},
		{
			name:          "Error to Querying (Invalid)",
			initialState:  domain.TaskStateError,
			nextState:     domain.TaskStateQuerying,
			expectedErr:   true,
			expectedState: domain.TaskStateError, // Should remain unchanged
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := &domain.Task{
				ID:      "test-id-state", // Use a dummy ID
				State:   tt.initialState,
				Payload: []byte("test-payload-state"),
			}
			err := task.Transition(tt.nextState)

			if tt.expectedErr {
				assert.Error(t, err, "Expected an error but got none")
			} else {
				assert.NoError(t, err, "Expected no error but got one")
				assert.Equal(t, tt.expectedState, task.State, "Task state did not transition as expected")
			}
			// If error is expected, state should not change
			if tt.expectedErr {
				assert.Equal(t, tt.initialState, task.State, "Task state should not change on invalid transition")
			}
		})
	}
}
