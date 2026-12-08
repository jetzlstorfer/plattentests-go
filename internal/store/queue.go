package store

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

const storageQueueAPIVersion = "2022-11-02"

// QueueMessage is a received Storage Queue message.
type QueueMessage struct {
	ID           string
	PopReceipt   string
	DequeueCount int
	Body         []byte
}

// MessageQueue sends, receives and deletes queue messages.
type MessageQueue interface {
	Send(ctx context.Context, body []byte) error
	Receive(ctx context.Context, visibilityTimeout time.Duration) (*QueueMessage, error)
	Delete(ctx context.Context, message QueueMessage) error
}

// AzureQueue is a MessageQueue backed by Azure Storage Queue.
type AzureQueue struct {
	account    string
	name       string
	credential azcore.TokenCredential
	client     *http.Client
}

// NewAzureQueue connects to queue name using the default Azure credential.
func NewAzureQueue(account, name string) (*AzureQueue, error) {
	if strings.TrimSpace(account) == "" || !validQueueName(name) {
		return nil, fmt.Errorf("azure storage account and a valid queue name are required")
	}
	credential, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("create Azure managed identity credential: %w", err)
	}
	return &AzureQueue{
		account:    account,
		name:       name,
		credential: credential,
		client:     &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// Send enqueues body as a base64-encoded message.
func (q *AzureQueue) Send(ctx context.Context, body []byte) error {
	message := struct {
		XMLName xml.Name `xml:"QueueMessage"`
		Text    string   `xml:"MessageText"`
	}{Text: base64.StdEncoding.EncodeToString(body)}
	payload, err := xml.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode queue message: %w", err)
	}
	request, err := q.newRequest(ctx, http.MethodPost, q.queueURL("/messages"), payload)
	if err != nil {
		return err
	}
	return q.do(request, http.StatusCreated)
}

// Receive dequeues at most one message, hiding it for visibilityTimeout. It
// returns nil when the queue is empty.
func (q *AzureQueue) Receive(ctx context.Context, visibilityTimeout time.Duration) (*QueueMessage, error) {
	seconds := int(visibilityTimeout.Seconds())
	if seconds < 1 {
		return nil, fmt.Errorf("queue visibility timeout must be at least one second")
	}
	endpoint, err := url.Parse(q.queueURL("/messages"))
	if err != nil {
		return nil, fmt.Errorf("build receive queue URL: %w", err)
	}
	query := endpoint.Query()
	query.Set("numofmessages", "1")
	query.Set("visibilitytimeout", strconv.Itoa(seconds))
	endpoint.RawQuery = query.Encode()
	request, err := q.newRequest(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	response, err := q.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("receive queue message: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("receive queue message returned HTTP %d", response.StatusCode)
	}
	var result struct {
		Messages []struct {
			ID           string `xml:"MessageId"`
			PopReceipt   string `xml:"PopReceipt"`
			DequeueCount int    `xml:"DequeueCount"`
			Text         string `xml:"MessageText"`
		} `xml:"QueueMessage"`
	}
	if err := xml.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode queue response: %w", err)
	}
	if len(result.Messages) == 0 {
		return nil, nil
	}
	message := result.Messages[0]
	body, err := base64.StdEncoding.DecodeString(strings.TrimSpace(message.Text))
	if err != nil {
		return nil, fmt.Errorf("decode queue message body: %w", err)
	}
	return &QueueMessage{
		ID:           message.ID,
		PopReceipt:   message.PopReceipt,
		DequeueCount: message.DequeueCount,
		Body:         body,
	}, nil
}

// Delete removes a received message using its pop receipt.
func (q *AzureQueue) Delete(ctx context.Context, message QueueMessage) error {
	if message.ID == "" || message.PopReceipt == "" {
		return fmt.Errorf("queue message id and pop receipt are required")
	}
	endpoint, err := url.Parse(q.queueURL("/messages/" + url.PathEscape(message.ID)))
	if err != nil {
		return fmt.Errorf("build delete queue URL: %w", err)
	}
	query := endpoint.Query()
	query.Set("popreceipt", message.PopReceipt)
	endpoint.RawQuery = query.Encode()
	request, err := q.newRequest(ctx, http.MethodDelete, endpoint.String(), nil)
	if err != nil {
		return err
	}
	return q.do(request, http.StatusNoContent)
}

func (q *AzureQueue) newRequest(ctx context.Context, method, endpoint string, body []byte) (*http.Request, error) {
	token, err := q.credential.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{"https://storage.azure.com/.default"}})
	if err != nil {
		return nil, fmt.Errorf("get Azure Storage token: %w", err)
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, fmt.Errorf("build Azure Queue request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token.Token)
	request.Header.Set("x-ms-date", time.Now().UTC().Format(http.TimeFormat))
	request.Header.Set("x-ms-version", storageQueueAPIVersion)
	if body != nil {
		request.Header.Set("Content-Type", "application/xml")
	}
	return request, nil
}

func (q *AzureQueue) do(request *http.Request, expectedStatus int) error {
	response, err := q.client.Do(request)
	if err != nil {
		return fmt.Errorf("send Azure Queue request: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != expectedStatus {
		return fmt.Errorf("azure queue request returned HTTP %d, want %d", response.StatusCode, expectedStatus)
	}
	return nil
}

func (q *AzureQueue) queueURL(path string) string {
	return fmt.Sprintf("https://%s.queue.core.windows.net/%s%s", q.account, q.name, path)
}

func validQueueName(name string) bool {
	if len(name) < 3 || len(name) > 63 {
		return false
	}
	for _, char := range name {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			return false
		}
	}
	return true
}
