package domain

import (
	"context"
	"fmt"
	"time"
)

// TaskProcessor defines the interface for interacting with task processing logic.
// This is defined in domain to break the import cycle with service package.
type TaskProcessor interface {
	NextState(ctx context.Context, taskID string, workerID string) error
	GetTask(ctx context.Context, taskID string) (*Task, error)
}

// Worker represents a single task processing unit.
type Worker struct {
	ID                       string
	Tasks                    chan *Task       // Channel to receive tasks
	taskProcessor            TaskProcessor    // Use the domain-defined interface
	isConditionalCheckFailed func(error) bool // Function to check specific error type
}

// NewWorker creates and returns a new Worker instance.
func NewWorker(id string, processor TaskProcessor, isConditionalCheckFailed func(error) bool) *Worker {
	return &Worker{
		ID:                       id,
		Tasks:                    make(chan *Task, 1), // Buffered channel to receive tasks
		taskProcessor:            processor,
		isConditionalCheckFailed: isConditionalCheckFailed,
	}
}

// SendTask sends a task to the worker's task channel.
func (w *Worker) SendTask(task *Task) {
	w.Tasks <- task
}

// Start begins the worker's processing loop.
func (w *Worker) Start(ctx context.Context) {
	fmt.Printf("Worker %s started\n", w.ID)
	for {
		select {
		case <-ctx.Done():
			fmt.Printf("Worker %s stopped\n", w.ID)
			return
		case task := <-w.Tasks:
			w.processTask(ctx, task)
		}
	}
}

func (w *Worker) processTask(ctx context.Context, task *Task) {
	fmt.Printf("Worker %s processing task %s (Current Status: %s)\n", w.ID, task.ID, task.Status)

	for task.State != TaskStateEnded && task.State != TaskStateError {
		select {
		case <-ctx.Done():
			fmt.Printf("Worker %s stopping task %s processing due to context cancellation\n", w.ID, task.ID)
			return
		default:
			err := w.taskProcessor.NextState(ctx, task.ID, w.ID)
			if err != nil {
				if w.isConditionalCheckFailed(err) {
					fmt.Printf("Worker %s - Task %s collision detected, re-fetching task state.\n", w.ID, task.ID)
					time.Sleep(100 * time.Millisecond) // Small backoff
					reFetchedTask, fetchErr := w.taskProcessor.GetTask(ctx, task.ID)
					if fetchErr != nil {
						fmt.Printf("Worker %s - Failed to re-fetch task %s after collision: %v\n", w.ID, task.ID, fetchErr)
						break
					}
					task = reFetchedTask
					continue
				} else {
					fmt.Printf("Worker %s - Error processing task %s: %v\n", w.ID, task.ID, err)
					break
				}
			}
			reFetchedTask, fetchErr := w.taskProcessor.GetTask(ctx, task.ID)
			if fetchErr != nil {
				fmt.Printf("Worker %s - Failed to re-fetch task %s after successful NextStatus: %v\n", w.ID, task.ID, fetchErr)
				break
			}
			task = reFetchedTask
			fmt.Printf("Worker %s advanced task %s to State: %s\n", w.ID, task.ID, task.State)
			time.Sleep(50 * time.Millisecond) // Simulate work
		}
	}
	fmt.Printf("Worker %s finished task %s (Final State: %s)\n", w.ID, task.ID, task.State)
}
