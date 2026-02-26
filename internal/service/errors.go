package service

import (
	"errors"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
)

// IsConditionalCheckFailed checks if the given error is a ConditionalCheckFailedException from DynamoDB.
func IsConditionalCheckFailed(err error) bool {
	var opErr *smithy.OperationError
	if errors.As(err, &opErr) {
		var condCheckFailedErr *types.ConditionalCheckFailedException
		if errors.As(opErr.Err, &condCheckFailedErr) {
			return true
		}
	}
	return false
}
