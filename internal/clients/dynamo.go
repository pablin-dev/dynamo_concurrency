package clients

import (
	"context"
	"log"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

// NewDynamoDBClient creates and returns a new generic DynamoDB Client.
func NewDynamoDBClient(ctx context.Context) *dynamodb.Client {
	useLocal := os.Getenv("USE_LOCAL_DB") == "true"
	endpoint := os.Getenv("DB_ENDPOINT")

	var cfg aws.Config
	var err error

	if useLocal {
		cfg, err = config.LoadDefaultConfig(ctx,
			config.WithRegion("us-east-1"),
			config.WithCredentialsProvider(credentials.StaticCredentialsProvider{
				Value: aws.Credentials{AccessKeyID: "local", SecretAccessKey: "local"},
			}),
		)
	} else {
		cfg, err = config.LoadDefaultConfig(ctx)
	}
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	return dynamodb.NewFromConfig(cfg, func(o *dynamodb.Options) {
		if useLocal {
			o.BaseEndpoint = aws.String(endpoint)
		}
	})
}
