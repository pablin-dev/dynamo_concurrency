package service

import (
	"context"
	"dynamostress/internal/domain"
	"dynamostress/internal/repository"
	"fmt"
	"time"
)

// taskProcessorAdapter implements domain.TaskProcessor using service.TaskService.
type taskProcessorAdapter struct {
	taskService TaskService
}

func (tpa *taskProcessorAdapter) NextState(ctx context.Context, taskID string, workerID string) error {
	return tpa.taskService.NextState(ctx, taskID, workerID)
}

func (tpa *taskProcessorAdapter) GetTask(ctx context.Context, taskID string) (*domain.Task, error) {
	return tpa.taskService.GetTask(ctx, taskID)
}

// WorkerPool manages a pool of workers and dispatches tasks to them.
type WorkerPool struct {
	numWorkers    int
	taskService   TaskService
	repo          repository.TaskRepository
	workers       []*domain.Worker
	taskQueue     chan *domain.Task
	stopCh        chan struct{}
	fetchInterval time.Duration
}

// NewWorkerPool creates and returns a new WorkerPool instance.
func NewWorkerPool(numWorkers int, taskService TaskService, repo repository.TaskRepository, fetchInterval time.Duration) *WorkerPool {
	pool := &WorkerPool{
		numWorkers:    numWorkers,
		taskService:   taskService,
		repo:          repo,
		workers:       make([]*domain.Worker, numWorkers),
		taskQueue:     make(chan *domain.Task, numWorkers), // Buffered channel
		stopCh:        make(chan struct{}),
		fetchInterval: fetchInterval,
	}

	processorAdapter := &taskProcessorAdapter{taskService: taskService}

	for i := 0; i < numWorkers; i++ {
		pool.workers[i] = domain.NewWorker(
			fmt.Sprintf("worker-%d", i+1),
			processorAdapter,
			IsConditionalCheckFailed,
		)
	}

	return pool
}

// Start starts the worker pool: launches workers and the task fetching goroutine.
func (wp *WorkerPool) Start(ctx context.Context) {
	fmt.Printf("WorkerPool starting with %d workers\n", wp.numWorkers)

	for _, worker := range wp.workers {
		go worker.Start(ctx) // Workers listen on their own 'tasks' channel
	}

	// Goroutine to fetch tasks periodically
	go func() {
		ticker := time.NewTicker(wp.fetchInterval)
		defer ticker.Stop()

		for {
			select {
			case <-wp.stopCh:
				fmt.Println("Task fetcher stopped")
				return
			case <-ticker.C:
				fmt.Println("Fetching new QUEUE tasks...")
				tasks, err := wp.repo.GetTasksByStatus(ctx, domain.TaskStatusQueue)
				if err != nil {
					fmt.Printf("Error fetching QUEUE tasks: %v\n", err)
					continue
				}
				fmt.Printf("Found %d QUEUE tasks\n", len(tasks))
				for _, task := range tasks {
					select {
					case wp.taskQueue <- task: // Dispatch task to the pool's main task queue
						fmt.Printf("Dispatched task %s to queue\n", task.ID)
					case <-wp.stopCh:
						fmt.Println("Task fetcher stopping during task dispatch")
						return
					default:
						// If taskQueue is full, skip for now. Tasks will be re-fetched in next cycle.
						fmt.Printf("Task queue full, skipping task %s for now\n", task.ID)
					}
				}
			}
		}
	}()

	// Goroutine to distribute tasks from the pool's main task queue to individual workers
	go func() {
		workerIndex := 0
		for {
			select {
			case <-wp.stopCh:
				fmt.Println("Task distributor stopped")
				return
			case task := <-wp.taskQueue:
				// Distribute tasks to workers in a round-robin fashion
				worker := wp.workers[workerIndex]
				select {
				case worker.Tasks <- task:
					fmt.Printf("Assigned task %s to worker %s\n", task.ID, worker.ID)
				case <-wp.stopCh:
					fmt.Println("Task distributor stopping during worker assignment")
					return
				}
				workerIndex = (workerIndex + 1) % wp.numWorkers
			}
		}
	}()
}

// Stop signals the worker pool to gracefully shut down.
func (wp *WorkerPool) Stop() {
	fmt.Println("Stopping WorkerPool...")
	close(wp.stopCh)
	// Optionally wait for workers to finish current tasks or add a timeout
	// For simplicity, we just close the stop channel
}
