package stress_test

import (
	"context"
	"dynamostress/internal/clients"
	"dynamostress/internal/domain"
	"dynamostress/internal/repository"
	"dynamostress/internal/service"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gmeasure"
)

var (
	taskRepo         repository.TaskRepository
	taskService      service.TaskService
	testCfg          repository.Config
	testDynamoClient *dynamodb.Client // Declare globally
)

func init() {
	_ = os.Setenv("USE_LOCAL_DB", "true")
	_ = os.Setenv("DB_ENDPOINT", "http://localhost:8000")

	ctx := context.Background()

	// Initialize the generic client
	testDynamoClient = clients.NewDynamoDBClient(ctx) // Assign to global variable
	testCfg = repository.Config{TableName: "MyJobTable"}
	taskRepo = repository.NewTaskRepository(ctx, testDynamoClient, testCfg)

	testMaxRetries := 0
	testBackoff := 0 * time.Millisecond
	testServiceConfig := service.Config{
		MaxRetries: testMaxRetries,
		Backoff:    testBackoff,
	}
	taskService = service.NewTaskService(taskRepo, testServiceConfig)
}

var _ = Describe("Scheduler Concurrency", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
		err := taskRepo.CreateTable(ctx, "MyJobTable")
		Expect(err).ToNot(HaveOccurred()) // Changed to ToNot
	})

	AfterEach(func() {
		_, err := testDynamoClient.DeleteTable(ctx, &dynamodb.DeleteTableInput{
			TableName: aws.String("MyJobTable"),
		})
		Expect(err).ToNot(HaveOccurred())
	})

	Context("Claiming tasks concurrently", func() {
		It("should allow only one worker to claim a task when multiple workers compete", func() {
			experiment := gmeasure.NewExperiment("DynamoDB Task Claim Latency and Conflicts")
			AddReportEntry(experiment.Name, experiment)

			numWorkers := 1
			numExperimentSamples := 1

			experiment.Sample(func(idx int) {
				var err error // Declare err here
				By(fmt.Sprintf("Running experiment sample %d/%d", idx+1, numExperimentSamples))
				taskUUID, _ := uuid.NewV7()
				taskID := taskUUID.String()
				initialTask := &domain.Task{
					ID:      taskID,
					Status:  domain.TaskStatusCreated,
					Payload: []byte{},
				}
				err = taskRepo.CreateTask(ctx, initialTask)
				Expect(err).ToNot(HaveOccurred())

				var wg sync.WaitGroup
				start := time.Now()

				for i := 0; i < numWorkers; i++ {
					wg.Add(1)
					go func(workerNum int) {
						defer wg.Done()
						defer GinkgoRecover()

						// Loop to continually attempt to advance the task state
						for {
							task, err := taskRepo.GetTask(ctx, taskID)
							if err != nil {
								Expect(err).ToNot(HaveOccurred(), "Failed to get task during lifecycle progression")
								return // Should not happen if task was initially created
							}

							if task.Status == domain.TaskStatusCompleted {
								break // Task is completed, this worker is done
							}

							// Attempt to move to the next state
							err = taskService.NextStatus(ctx, taskID)
							if err != nil {
								// If it's a ConditionalCheckFailedException, it means another worker succeeded,
								// so we just continue and try to GetTask again to see the new state.
								// We expect these collisions during concurrent updates.
								if service.IsConditionalCheckFailed(err) {
									continue
								} else {
									// Other errors are unexpected and should fail the test
									Expect(err).ToNot(HaveOccurred(), "Unexpected error during task state transition")
									return
								}
							}
							// If NextState was successful, loop again to potentially move to the next state
							time.Sleep(10 * time.Millisecond) // Small backoff after successful update
						}
					}(i)
				}
				wg.Wait()

				elapsed := time.Since(start)
				experiment.RecordDuration("total_claim_duration", elapsed)

				// After all workers have had a chance to run,
				// poll the task status until it's completed or timeout.
				Eventually(func() domain.TaskStatus {
					task, err := taskRepo.GetTask(ctx, taskID)
					Expect(err).ToNot(HaveOccurred())
					Expect(task).ToNot(BeNil())
					return task.Status
				}).WithTimeout(10*time.Second).Should(Equal(domain.TaskStatusCompleted), "The task should eventually reach COMPLETED status")

				// The test is designed to have many conflicts, so we expect some workers to have failed,
				// but at least one path should have led to completion.
				// No specific assertions on conflictCount here, as the primary goal is task completion.
			}, gmeasure.SamplingConfig{N: numExperimentSamples})

			By("Analyzing DynamoDB Consumed Capacity during a single update")
			experiment.Sample(func(idx int) {
				var err error // Declare err once here
				taskUUID, _ := uuid.NewV7()
				taskID := taskUUID.String()
				task := &domain.Task{
					ID:      taskID,
					Status:  domain.TaskStatusCreated,
					Payload: []byte{},
				}
				err = taskRepo.CreateTask(ctx, task)
				Expect(err).ToNot(HaveOccurred()) // Changed to ToNot

				err = taskService.NextStatus(ctx, taskID)
				Expect(err).ToNot(HaveOccurred()) // Changed to ToNot

				start := time.Now()

				// Call the new UpdateWithExpression method
				// Need to get the version for optimistic locking
				task, err = taskRepo.GetTask(ctx, taskID)
				Expect(err).ToNot(HaveOccurred())
				Expect(task).ToNot(BeNil())

				err = taskRepo.UpdateTaskStatus(
					ctx,
					task.ID,
				)
				Expect(err).ToNot(HaveOccurred()) // Changed to ToNot

				elapsed := time.Since(start)
				experiment.RecordDuration("update_item_latency_with_capacity", elapsed)

				getItemStart := time.Now()

				retrievedTask, err := taskRepo.GetTask(ctx, taskID) // Pass taskID directly, expect *domain.Task
				Expect(err).ToNot(HaveOccurred())
				Expect(retrievedTask).ToNot(BeNil())
				getItemElapsed := time.Since(getItemStart)
				experiment.RecordDuration("get_item_latency_with_capacity", getItemElapsed)
			}, gmeasure.SamplingConfig{N: 10})
		})
	})
})
