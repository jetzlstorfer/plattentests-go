package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
)

// AzureBlobStore is a BlobStore backed by an Azure Storage blob container.
type AzureBlobStore struct {
	client    *azblob.Client
	container string
}

// NewAzureBlobStore connects to container using the default Azure credential.
func NewAzureBlobStore(accountName, container string) (*AzureBlobStore, error) {
	if accountName == "" || container == "" {
		return nil, fmt.Errorf("azure storage account and snapshot container are required")
	}
	credential, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("create Azure managed identity credential: %w", err)
	}
	serviceURL := fmt.Sprintf("https://%s.blob.core.windows.net/", accountName)
	client, err := azblob.NewClient(serviceURL, credential, nil)
	if err != nil {
		return nil, fmt.Errorf("create Azure Blob client: %w", err)
	}
	return &AzureBlobStore{client: client, container: container}, nil
}

func (s *AzureBlobStore) Read(ctx context.Context, name string) ([]byte, string, error) {
	response, err := s.client.DownloadStream(ctx, s.container, name, nil)
	if err != nil {
		return nil, "", mapAzureBlobError(err)
	}
	data, readErr := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	if readErr != nil {
		return nil, "", fmt.Errorf("read downloaded blob %q: %w", name, readErr)
	}
	if closeErr != nil {
		return nil, "", fmt.Errorf("close downloaded blob %q: %w", name, closeErr)
	}
	if response.ETag == nil {
		return nil, "", fmt.Errorf("downloaded blob %q has no ETag", name)
	}
	return data, string(*response.ETag), nil
}

func (s *AzureBlobStore) Write(ctx context.Context, name string, data []byte, condition WriteCondition) (string, error) {
	accessConditions := &blob.AccessConditions{}
	if condition.IfNotExists {
		etag := azcore.ETag("*")
		accessConditions.ModifiedAccessConditions = &blob.ModifiedAccessConditions{IfNoneMatch: &etag}
	} else if condition.ETag != "" {
		etag := azcore.ETag(condition.ETag)
		accessConditions.ModifiedAccessConditions = &blob.ModifiedAccessConditions{IfMatch: &etag}
	}
	contentType := "application/json"
	response, err := s.client.UploadBuffer(ctx, s.container, name, data, &azblob.UploadBufferOptions{
		AccessConditions: accessConditions,
		HTTPHeaders:      &blob.HTTPHeaders{BlobContentType: &contentType},
	})
	if err != nil {
		return "", mapAzureBlobError(err)
	}
	if response.ETag == nil {
		return "", fmt.Errorf("uploaded blob %q has no ETag", name)
	}
	return string(*response.ETag), nil
}

func mapAzureBlobError(err error) error {
	var responseErr *azcore.ResponseError
	if errors.As(err, &responseErr) {
		switch responseErr.StatusCode {
		case http.StatusNotFound:
			return fmt.Errorf("%w: %v", ErrNotFound, err)
		case http.StatusPreconditionFailed, http.StatusConflict:
			return fmt.Errorf("%w: %v", ErrPreconditionFailed, err)
		}
	}
	return err
}
