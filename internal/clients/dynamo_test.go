package clients_test

import (
	"context"
	"dynamostress/internal/clients"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewDynamoDBClient_Local(t *testing.T) {
	// Set environment variables for local DB
	t.Setenv("USE_LOCAL_DB", "true")
	t.Setenv("DB_ENDPOINT", "http://localhost:8000")

	ctx := context.Background()
	client := clients.NewDynamoDBClient(ctx)

	assert.NotNil(t, client, "Expected client to be non-nil")
}

func TestNewDynamoDBClient_Cloud(t *testing.T) {
	// Ensure USE_LOCAL_DB is not true
	t.Setenv("USE_LOCAL_DB", "false")
	// Set dummy AWS credentials to avoid LoadDefaultConfig failure if env is empty
	t.Setenv("AWS_ACCESS_KEY_ID", "dummy")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "dummy")
	t.Setenv("AWS_REGION", "us-east-1")

	ctx := context.Background()
	client := clients.NewDynamoDBClient(ctx)

	assert.NotNil(t, client, "Expected client to be non-nil")
}
