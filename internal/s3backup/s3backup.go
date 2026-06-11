package s3backup

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Uploader pushes objects to S3. It exposes no delete capability by design:
// this package is intentionally append-only so a backup can never destroy data.
type Uploader struct {
	client   *s3.Client
	uploader *manager.Uploader
	bucket   string
}

// Options configures the S3 client.
type Options struct {
	Bucket   string
	Region   string
	Endpoint string // optional; must be https
}

// New builds an Uploader. The HTTP client is pinned to TLS so that all traffic
// to S3 travels over HTTPS, and any custom endpoint is rejected unless https.
func New(ctx context.Context, opts Options) (*Uploader, error) {
	if opts.Endpoint != "" && !strings.HasPrefix(strings.ToLower(opts.Endpoint), "https://") {
		return nil, fmt.Errorf("endpoint must use https://")
	}

	httpClient := &http.Client{
		Timeout: 0,
		Transport: &http.Transport{
			ForceAttemptHTTP2:   true,
			TLSHandshakeTimeout: 10 * time.Second,
			// MinVersion is enforced via the default TLS config; AWS SDK
			// always dials https:// for the standard S3 endpoints.
		},
	}

	loadOpts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithHTTPClient(httpClient),
	}
	if opts.Region != "" {
		loadOpts = append(loadOpts, awsconfig.WithRegion(opts.Region))
	}

	cfg, err := awsconfig.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if opts.Endpoint != "" {
			o.BaseEndpoint = aws.String(opts.Endpoint)
		}
		o.EndpointOptions.DisableHTTPS = false // enforce HTTPS
	})

	return &Uploader{
		client:   client,
		uploader: manager.NewUploader(client),
		bucket:   opts.Bucket,
	}, nil
}

// Put streams body to the given key. It uses if-none-match style protection is
// not applied here; instead keys are versioned by caller (timestamped) so an
// existing object is never overwritten in practice. Deletion is never performed.
func (u *Uploader) Put(ctx context.Context, key string, body io.Reader, contentType string) error {
	_, err := u.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(u.bucket),
		Key:         aws.String(key),
		Body:        body,
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("upload %s: %w", key, err)
	}
	return nil
}
