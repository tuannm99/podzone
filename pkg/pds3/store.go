// Package pds3 keeps files in any storage with an S3 API.
package pds3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const (
	uploadLifetime   = 10 * time.Minute
	downloadLifetime = 15 * time.Minute
)

type Config struct {
	Endpoint string `mapstructure:"endpoint"`
	// PublicEndpoint is the same storage as browsers reach it.
	PublicEndpoint string `mapstructure:"public_endpoint"`
	Region         string `mapstructure:"region"`
	Bucket         string `mapstructure:"bucket"`
	AccessKey      string `mapstructure:"access_key"`
	SecretKey      string `mapstructure:"secret_key"`
}

// Validate also fills in the values that have a default.
func (c *Config) Validate() error {
	if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return errors.New("storage needs endpoint, bucket, access_key and secret_key")
	}
	if c.PublicEndpoint == "" {
		c.PublicEndpoint = c.Endpoint
	}
	if c.Region == "" {
		c.Region = "us-east-1"
	}
	return nil
}

// Store is one bucket. Its errors are fs.ErrNotExist when an object is missing.
type Store struct {
	bucket string
	client *s3.Client
	// signer makes links for browsers, which reach the storage at another address.
	signer *s3.PresignClient
}

func New(cfg Config) *Store {
	client := func(endpoint string) *s3.Client {
		return s3.New(s3.Options{
			BaseEndpoint: aws.String(endpoint),
			Region:       cfg.Region,
			Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
			UsePathStyle: true,
			// Not every S3 server knows the newer checksums.
			RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
			ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		})
	}
	return &Store{
		bucket: cfg.Bucket,
		client: client(cfg.Endpoint),
		signer: s3.NewPresignClient(client(cfg.PublicEndpoint)),
	}
}

// In is another bucket of the same storage.
func (s *Store) In(bucket string) *Store {
	other := *s
	other.bucket = bucket
	return &other
}

// EnsureBucket creates the bucket when it is missing.
func (s *Store) EnsureBucket(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.bucket})
	if err == nil {
		return nil
	}
	if statusOf(err) != http.StatusNotFound {
		return fmt.Errorf("look for bucket: %w", err)
	}
	if _, err := s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: &s.bucket}); err != nil {
		return fmt.Errorf("create bucket: %w", err)
	}
	return nil
}

// Get leaves the reader to the caller to close.
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return nil, storeError("read object", err)
	}
	return out.Body, nil
}

func (s *Store) Size(ctx context.Context, key string) (int64, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return 0, storeError("look for object", err)
	}
	return aws.ToInt64(out.ContentLength), nil
}

func (s *Store) Put(ctx context.Context, key string, contentType string, data []byte) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, ContentType: &contentType, Body: bytes.NewReader(data),
	})
	return storeError("write object", err)
}

// Copy lets the storage copy an object of the other bucket.
func (s *Store) Copy(ctx context.Context, from *Store, fromKey string, key string) error {
	source := (&url.URL{Path: from.bucket + "/" + fromKey}).EscapedPath()
	_, err := s.client.CopyObject(ctx, &s3.CopyObjectInput{Bucket: &s.bucket, Key: &key, CopySource: &source})
	return storeError("copy object", err)
}

func (s *Store) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	if err = storeError("delete object", err); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// UploadURL accepts one PNG of exactly this size.
func (s *Store) UploadURL(ctx context.Context, key string, size int64) (string, error) {
	request, err := s.signer.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: &s.bucket, Key: &key, ContentType: aws.String("image/png"), ContentLength: &size,
	}, s3.WithPresignExpires(uploadLifetime))
	if err != nil {
		return "", fmt.Errorf("sign upload: %w", err)
	}
	return request.URL, nil
}

// DownloadURL gives the file a name when filename is not empty.
func (s *Store) DownloadURL(ctx context.Context, key string, filename string) (string, error) {
	input := &s3.GetObjectInput{Bucket: &s.bucket, Key: &key}
	if filename != "" {
		input.ResponseContentDisposition = aws.String(
			mime.FormatMediaType("attachment", map[string]string{"filename": filename}),
		)
	}
	request, err := s.signer.PresignGetObject(ctx, input, s3.WithPresignExpires(downloadLifetime))
	if err != nil {
		return "", fmt.Errorf("sign download: %w", err)
	}
	return request.URL, nil
}

func storeError(action string, err error) error {
	if err == nil {
		return nil
	}
	if statusOf(err) == http.StatusNotFound {
		return fmt.Errorf("%s: %w", action, fs.ErrNotExist)
	}
	return fmt.Errorf("%s: %w", action, err)
}

func statusOf(err error) int {
	var response *awshttp.ResponseError
	if errors.As(err, &response) {
		return response.HTTPStatusCode()
	}
	return 0
}
