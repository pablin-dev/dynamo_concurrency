package repository

import (
	"context"
	"dynamostress/internal/domain"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Config holds configuration parameters for the repository.
type Config struct {
	TableName string
}

const (
	TaskPkPrefix = "TASK#"
	MetadataSK   = "METADATA"
)

type DynamoTaskItem struct {
	PK       string            `dynamodbav:"PK"`
	SK       string            `dynamodbav:"SK"`
	Status   domain.TaskStatus `dynamodbav:"Status"` // Correctly map to "Status" for GSI
	State    domain.TaskState  `dynamodbav:"State"`
	Payload  []byte            `dynamodbav:"Payload,omitempty"`
	Version  int               `dynamodbav:"Version"`
	WorkerID string            `dynamodbav:"WorkerID,omitempty"`
}

func (d *DynamoTaskItem) ToTask() *domain.Task {
	return &domain.Task{
		ID:       d.PK[len(TaskPkPrefix):],
		Status:   d.Status,
		State:    d.State,
		Payload:  d.Payload,
		Version:  d.Version,
		WorkerID: d.WorkerID,
	}
}

func MapFromTask(task *domain.Task) *DynamoTaskItem {
	return &DynamoTaskItem{
		PK:       TaskPkPrefix + task.ID,
		SK:       MetadataSK,
		Status:   task.Status,
		State:    task.State,
		Payload:  task.Payload,
		Version:  task.Version,
		WorkerID: task.WorkerID,
	}
}

type dynamoTask struct {
	client *dynamodb.Client
	config Config
}

// NewTaskRepository creates and returns a new TaskRepository instance.
func NewTaskRepository(ctx context.Context, client *dynamodb.Client, cfg Config) TaskRepository {
	return &dynamoTask{client: client, config: cfg}
}

func (d *dynamoTask) CreateTask(ctx context.Context, task *domain.Task) error {
	if task == nil {
		return fmt.Errorf("task cannot be nil")
	}
	task.Version = 1

	dynamoItem := MapFromTask(task)

	item, err := attributevalue.MarshalMap(dynamoItem)
	if err != nil {
		return fmt.Errorf("failed to marshal dynamoDBTaskItem to DynamoDB AttributeValue map: %w", err)
	}

	itemInput := dynamodb.PutItemInput{
		TableName: aws.String(d.config.TableName),
		Item:      item,
	}

	_, err = d.client.PutItem(ctx, &itemInput)
	return err
}

// GetTask returns a task by its ID and its current version for optimistic locking.
func (d *dynamoTask) GetTask(ctx context.Context, id string) (*domain.Task, error) {
	pk := TaskPkPrefix + id
	sk := MetadataSK

	key := map[string]types.AttributeValue{
		"PK": &types.AttributeValueMemberS{Value: pk},
		"SK": &types.AttributeValueMemberS{Value: sk},
	}

	result, err := d.client.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(d.config.TableName),
		Key:       key,
	})
	if err != nil {
		return nil, err
	}
	if result.Item == nil {
		return nil, nil // Item not found
	}

	var dynamoItem DynamoTaskItem
	err = attributevalue.UnmarshalMap(result.Item, &dynamoItem)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal DynamoDB AttributeValue map to dynamoDBTaskItem: %w", err)
	}

	// Convert dynamoDBTaskItem back to entity.Task
	task := dynamoItem.ToTask()
	return task, nil
}

// UpdateTaskStatus updates a task's status, applying optimistic locking.
func (d *dynamoTask) UpdateTaskStatus(ctx context.Context, id string) error {
	key := map[string]any{
		"PK": TaskPkPrefix + id,
		"SK": MetadataSK,
	}

	// First, get the existing item to retrieve its current version for optimistic locking
	existingTask, err := d.GetTask(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get existing item for update: %w", err)
	}
	if existingTask == nil {
		return errors.New("task not found")
	}

	nextStatus, err := existingTask.GetDefaultNextStatus()
	if err != nil {
		return err // Task is in final status or unknown
	}

	currentVersion := existingTask.Version
	newVersion := currentVersion + 1
	updatedAt := time.Now()

	updateExpression := "SET #s = :s, UpdatedAt = :u, Version = :v"
	conditionExpression := "attribute_exists(PK) AND Version = :currentVersion"

	expressionAttributeNames := map[string]string{"#s": "Status"}
	expressionAttributeValues := map[string]any{
		":s":              nextStatus,
		":u":              updatedAt,
		":v":              newVersion,
		":currentVersion": currentVersion,
	}

	dynamoKey, err := attributevalue.MarshalMap(key)
	if err != nil {
		return fmt.Errorf("failed to marshal key to DynamoDB AttributeValue map: %w", err)
	}

	dynamoExprAttrValues, err := attributevalue.MarshalMap(expressionAttributeValues)
	if err != nil {
		return fmt.Errorf("failed to marshal expression attribute values to DynamoDB AttributeValue map: %w", err)
	}

	input := &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.config.TableName),
		Key:                       dynamoKey,
		UpdateExpression:          aws.String(updateExpression),
		ConditionExpression:       aws.String(conditionExpression),
		ExpressionAttributeValues: dynamoExprAttrValues,
		ExpressionAttributeNames:  expressionAttributeNames,
		ReturnValues:              types.ReturnValueNone,
	}

	_, err = d.client.UpdateItem(ctx, input)
	return err
}

// UpdateTaskStateAndStatus updates a task's status, state, worker ID, and applies optimistic locking.
func (d *dynamoTask) UpdateTaskStateAndStatus(ctx context.Context, task *domain.Task) error {
	key := map[string]any{
		"PK": TaskPkPrefix + task.ID,
		"SK": MetadataSK,
	}

	// For optimistic locking, we need to compare the current version in DB with task.Version - 1
	// The task object passed to this function already has its version incremented by the service layer.
	currentVersionInDB := task.Version - 1
	newVersion := task.Version
	updatedAt := time.Now()

	updateExpression := "SET #s = :s, #state = :state, WorkerID = :workerID, UpdatedAt = :u, Version = :v"
	conditionExpression := "attribute_exists(PK) AND Version = :currentVersion"

	expressionAttributeNames := map[string]string{
		"#s":     "Status",
		"#state": "State",
	}
	expressionAttributeValues := map[string]any{
		":s":              task.Status,
		":state":          task.State,
		":workerID":       task.WorkerID,
		":u":              updatedAt,
		":v":              newVersion,
		":currentVersion": currentVersionInDB,
	}

	dynamoKey, err := attributevalue.MarshalMap(key)
	if err != nil {
		return fmt.Errorf("failed to marshal key to DynamoDB AttributeValue map: %w", err)
	}

	dynamoExprAttrValues, err := attributevalue.MarshalMap(expressionAttributeValues)
	if err != nil {
		return fmt.Errorf("failed to marshal expression attribute values to DynamoDB AttributeValue map: %w", err)
	}

	input := &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.config.TableName),
		Key:                       dynamoKey,
		UpdateExpression:          aws.String(updateExpression),
		ConditionExpression:       aws.String(conditionExpression),
		ExpressionAttributeValues: dynamoExprAttrValues,
		ExpressionAttributeNames:  expressionAttributeNames,
		ReturnValues:              types.ReturnValueNone,
	}

	_, err = d.client.UpdateItem(ctx, input)
	return err
}

// GetTasksByStatus returns a list of tasks that match the given status.
// It queries the StatusGSI.
func (d *dynamoTask) GetTasksByStatus(ctx context.Context, status domain.TaskStatus) ([]*domain.Task, error) {
	queryInput := &dynamodb.QueryInput{
		TableName:              aws.String(d.config.TableName),
		IndexName:              aws.String("StatusGSI"),
		KeyConditionExpression: aws.String("#s = :state"), // #s maps to "Status" as per GSI
		ExpressionAttributeNames: map[string]string{
			"#s": "Status",
		},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":state": &types.AttributeValueMemberS{Value: string(status)},
		},
	}

	result, err := d.client.Query(ctx, queryInput)
	if err != nil {
		return nil, fmt.Errorf("failed to query tasks by status %s: %w", status, err)
	}

	var dynamoItems []DynamoTaskItem
	err = attributevalue.UnmarshalListOfMaps(result.Items, &dynamoItems)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal DynamoDB items to DynamoTaskItem slice: %w", err)
	}

	tasks := make([]*domain.Task, len(dynamoItems))
	for i, item := range dynamoItems {
		tasks[i] = item.ToTask()
	}

	return tasks, nil
}

func (d *dynamoTask) DeleteTask(ctx context.Context, id string) error {
	pk := TaskPkPrefix + id
	sk := MetadataSK

	key := map[string]types.AttributeValue{
		"PK": &types.AttributeValueMemberS{Value: pk},
		"SK": &types.AttributeValueMemberS{Value: sk},
	}

	_, err := d.client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: aws.String(d.config.TableName),
		Key:       key,
	})
	return err
}

// CreateTable implements the Client interface's CreateTable method.
func (d *dynamoTask) CreateTable(ctx context.Context, tableName string) error {
	input := &dynamodb.CreateTableInput{
		TableName: aws.String(tableName),
		AttributeDefinitions: []types.AttributeDefinition{
			{AttributeName: aws.String("PK"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("SK"), AttributeType: types.ScalarAttributeTypeS},
			{AttributeName: aws.String("Status"), AttributeType: types.ScalarAttributeTypeS},
		},
		KeySchema: []types.KeySchemaElement{
			{AttributeName: aws.String("PK"), KeyType: types.KeyTypeHash},
			{AttributeName: aws.String("SK"), KeyType: types.KeyTypeRange},
		},
		GlobalSecondaryIndexes: []types.GlobalSecondaryIndex{
			{
				IndexName: aws.String("StatusGSI"),
				KeySchema: []types.KeySchemaElement{
					{AttributeName: aws.String("Status"), KeyType: types.KeyTypeHash},
					{AttributeName: aws.String("PK"), KeyType: types.KeyTypeRange},
				},
				Projection: &types.Projection{
					ProjectionType: types.ProjectionTypeAll,
				},
			},
		},
		BillingMode: types.BillingModePayPerRequest, // On-demand billing
	}

	_, err := d.client.CreateTable(ctx, input)
	if err != nil {
		var resourceInUseException *types.ResourceInUseException
		if errors.As(err, &resourceInUseException) {
			log.Printf("Table %s already exists, skipping creation. Waiting for it to become active...", tableName)
			return d.waitUntilTableAndGSIsActive(ctx, tableName)
		}
		return fmt.Errorf("failed to create table %s: %w", tableName, err)
	}
	log.Printf("Table %s created successfully. Waiting for it to become active...", tableName)

	return d.waitUntilTableAndGSIsActive(ctx, tableName)
}

// waitUntilTableAndGSIsActive polls the table status until it and its GSIs are active.
func (d *dynamoTask) waitUntilTableAndGSIsActive(ctx context.Context, tableName string) error {
	waiter := dynamodb.NewTableExistsWaiter(d.client)
	err := waiter.Wait(ctx, &dynamodb.DescribeTableInput{
		TableName: aws.String(tableName),
	}, 5*time.Minute)

	if err != nil {
		return fmt.Errorf("failed to wait for table %s to become active: %w", tableName, err)
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	timeoutCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	log.Printf("Waiting for GSIs of table %s to become active...", tableName)
	for {
		select {
		case <-timeoutCtx.Done():
			return fmt.Errorf("timed out waiting for GSIs of table %s to become active: %w", tableName, timeoutCtx.Err())
		case <-ticker.C:
			describeInput := &dynamodb.DescribeTableInput{
				TableName: aws.String(tableName),
			}
			describeOutput, err := d.client.DescribeTable(ctx, describeInput)
			if err != nil {
				return fmt.Errorf("failed to describe table %s while waiting for GSI: %w", tableName, err)
			}

			allGSIsActive := true
			if len(describeOutput.Table.GlobalSecondaryIndexes) > 0 {
				for _, gsi := range describeOutput.Table.GlobalSecondaryIndexes {
					if gsi.IndexStatus != types.IndexStatusActive {
						allGSIsActive = false
						break
					}
				}
			}

			if allGSIsActive {
				log.Printf("All GSIs of table %s are active.", tableName)
				return nil
			}
			log.Printf("GSIs of table %s not yet active, retrying...", tableName)
		}
	}
}
