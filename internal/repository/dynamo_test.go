package repository_test

import (
	"context"
	"dynamostress/internal/clients"
	"dynamostress/internal/domain"
	"dynamostress/internal/repository"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	testDynamoClient *dynamodb.Client
)

func setupTest(t *testing.T) (repository.TaskRepository, repository.Config, string) {
	// Set up local DynamoDB environment variables
	_ = os.Setenv("USE_LOCAL_DB", "true")
	_ = os.Setenv("DB_ENDPOINT", "http://localhost:8000")

	ctx := context.Background()
	testDynamoClient = clients.NewDynamoDBClient(ctx)

	// Generate a unique table name for the test run
	testTableName := fmt.Sprintf("TestTable-%d", time.Now().UnixNano())
	testConfig := repository.Config{TableName: testTableName}
	testTaskRepo := repository.NewTaskRepository(ctx, testDynamoClient, testConfig)

	// Create the test table
	err := testTaskRepo.CreateTable(ctx, testTableName)
	require.NoError(t, err, "Failed to create test table")

	return testTaskRepo, testConfig, testTableName
}

func teardownTest(t *testing.T, testTableName string) {
	ctx := context.Background()
	_, err := testDynamoClient.DeleteTable(ctx, &dynamodb.DeleteTableInput{
		TableName: &testTableName,
	})
	require.NoError(t, err, "Failed to delete test table")
}

func TestGetTasksByStatus(t *testing.T) {
	testTaskRepo, _, testTableName := setupTest(t)
	defer teardownTest(t, testTableName)

	ctx := context.Background()

	// Create some tasks with different statuses
	task1ID := uuid.New().String()
	task2ID := uuid.New().String()
	task3ID := uuid.New().String()
	task4ID := uuid.New().String()

	task1 := &domain.Task{ID: task1ID, Status: domain.TaskStatusCreated, Payload: []byte("payload1")}
	task2 := &domain.Task{ID: task2ID, Status: domain.TaskStatusQueue, Payload: []byte("payload2")}
	task3 := &domain.Task{ID: task3ID, Status: domain.TaskStatusRunning, Payload: []byte("payload3")}
	task4 := &domain.Task{ID: task4ID, Status: domain.TaskStatusQueue, Payload: []byte("payload4")} // Another QUEUE task

	require.NoError(t, testTaskRepo.CreateTask(ctx, task1))
	require.NoError(t, testTaskRepo.CreateTask(ctx, task2))
	require.NoError(t, testTaskRepo.CreateTask(ctx, task3))
	require.NoError(t, testTaskRepo.CreateTask(ctx, task4))

	t.Run("get created tasks", func(t *testing.T) {
		assert.EventuallyWithT(t, func(c *assert.CollectT) {
			tasks, err := testTaskRepo.GetTasksByStatus(ctx, domain.TaskStatusCreated)
			assert.NoError(c, err)
			assert.Len(c, tasks, 1)
			if len(tasks) > 0 { // Only assert on ID if there's an item to prevent index out of range
				assert.Equal(c, task1ID, tasks[0].ID)
				assert.Equal(c, domain.TaskStatusCreated, tasks[0].Status)
			}
		}, 10*time.Second, 100*time.Millisecond, "Timed out waiting for CREATED tasks to appear in GSI")
	})

	t.Run("get queue tasks", func(t *testing.T) {
		assert.EventuallyWithT(t, func(c *assert.CollectT) {
			tasks, err := testTaskRepo.GetTasksByStatus(ctx, domain.TaskStatusQueue)
			assert.NoError(c, err)
			assert.Len(c, tasks, 2)
			// DynamoDB query results are not guaranteed to be in a specific order without a sort key
			// So we'll check for presence if tasks are found
			if len(tasks) == 2 {
				foundTask2 := false
				foundTask4 := false
				for _, task := range tasks {
					if task.ID == task2ID {
						foundTask2 = true
					}
					if task.ID == task4ID {
						foundTask4 = true
					}
					assert.Equal(c, domain.TaskStatusQueue, task.Status)
				}
				assert.True(c, foundTask2 && foundTask4, "Expected to find task2 and task4")
			}
		}, 10*time.Second, 100*time.Millisecond, "Timed out waiting for QUEUE tasks to appear in GSI")
	})

	t.Run("get running tasks", func(t *testing.T) {
		assert.EventuallyWithT(t, func(c *assert.CollectT) {
			tasks, err := testTaskRepo.GetTasksByStatus(ctx, domain.TaskStatusRunning)
			assert.NoError(c, err)
			assert.Len(c, tasks, 1)
			if len(tasks) > 0 {
				assert.Equal(c, task3ID, tasks[0].ID)
				assert.Equal(c, domain.TaskStatusRunning, tasks[0].Status)
			}
		}, 10*time.Second, 100*time.Millisecond, "Timed out waiting for RUNNING tasks to appear in GSI")
	})

	t.Run("get non-existent status tasks", func(t *testing.T) {
		assert.EventuallyWithT(t, func(c *assert.CollectT) {
			tasks, err := testTaskRepo.GetTasksByStatus(ctx, domain.TaskStatusCompleted)
			assert.NoError(c, err)
			assert.Empty(c, tasks)
		}, 10*time.Second, 100*time.Millisecond, "Timed out waiting for non-existent tasks to remain empty in GSI")
	})

	// Clean up tasks created in this test
	require.NoError(t, testTaskRepo.DeleteTask(ctx, task1ID))
	require.NoError(t, testTaskRepo.DeleteTask(ctx, task2ID))
	require.NoError(t, testTaskRepo.DeleteTask(ctx, task3ID))
	require.NoError(t, testTaskRepo.DeleteTask(ctx, task4ID))
}
