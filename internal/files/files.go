// Package files opens the storage that all our programs share.
package files

import (
	"cmp"
	"context"
	"os"

	"github.com/metap-org/metap/pkg/kit/env"
	"github.com/metap-org/metap/pkg/storage/s3store"
)

// Open uses the bucket that S3_BUCKET and the other settings of cmd/podzone name.
func Open(ctx context.Context) (*s3store.S3ObjectStore, error) {
	settings := s3store.S3ObjectStoreConfig{
		EndpointURL:       os.Getenv("S3_ENDPOINT"),
		PublicEndpointURL: os.Getenv("S3_PUBLIC_ENDPOINT"),
		Region:            cmp.Or(os.Getenv("S3_REGION"), "us-east-1"),
		AccessKey:         os.Getenv("S3_ACCESS_KEY"),
		SecretKey:         os.Getenv("S3_SECRET_KEY"),
		ForcePathStyle:    true,
	}
	var err error
	if settings.Bucket, err = env.Require("S3_BUCKET"); err != nil {
		return nil, err
	}
	return s3store.NewS3ObjectStore(ctx, settings)
}
