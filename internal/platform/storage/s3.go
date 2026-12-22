package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

// S3Config configures the S3-compatible driver.
type S3Config struct {
	Bucket          string
	Region          string
	Endpoint        string // empty for AWS; e.g. https://<account>.r2.cloudflarestorage.com or http://127.0.0.1:9000 (MinIO)
	AccessKeyID     string // empty = default AWS credential chain (instance role, env)
	SecretAccessKey string
	ForcePathStyle  bool
	HTTPClient      *http.Client // optional (tests)
}

// S3 implements Storage for AWS S3, Cloudflare R2 and MinIO.
type S3 struct {
	cli     *s3.Client
	presign *s3.PresignClient
	bucket  string
	driver  string
}

// NewS3 builds the driver. It performs no network call.
func NewS3(ctx context.Context, c S3Config) (*S3, error) {
	if c.Bucket == "" {
		return nil, errors.New("storage: S3 bucket is required")
	}
	if c.Region == "" {
		c.Region = "auto"
	}
	opts := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(c.Region)}
	if c.AccessKeyID != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(c.AccessKeyID, c.SecretAccessKey, "")))
	}
	if c.HTTPClient != nil {
		opts = append(opts, awsconfig.WithHTTPClient(c.HTTPClient))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("storage: aws config: %w", err)
	}
	cli := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if c.Endpoint != "" {
			o.BaseEndpoint = aws.String(c.Endpoint)
		}
		o.UsePathStyle = c.ForcePathStyle
		// R2 and MinIO do not support every flexible-checksum header; only send checksums when an operation needs them.
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})
	driver := DriverS3
	if strings.Contains(c.Endpoint, "r2.cloudflarestorage.com") {
		driver = DriverR2
	}
	return &S3{cli: cli, presign: s3.NewPresignClient(cli), bucket: c.Bucket, driver: driver}, nil
}

// Driver implements Storage.
func (s *S3) Driver() string { return s.driver }

// Bucket implements Storage.
func (s *S3) Bucket() string { return s.bucket }

func mapErr(err error) error {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchBucket": // the setup is wrong, the file may well be there
			return err
		case "NoSuchKey", "NotFound", "404":
			return ErrNotFound
		}
	}
	var re interface{ HTTPStatusCode() int }
	if errors.As(err, &re) && re.HTTPStatusCode() == http.StatusNotFound {
		return ErrNotFound
	}
	return err
}

// Put implements Storage. Pass an io.ReadSeeker (bytes.Reader, *os.File) where possible so the SDK can sign the body.
func (s *S3) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	in := &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Body: r, ContentType: aws.String(contentType)}
	if size >= 0 {
		in.ContentLength = aws.Int64(size)
	}
	_, err := s.cli.PutObject(ctx, in)
	return mapErr(err)
}

// Get implements Storage.
func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.cli.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, mapErr(err)
	}
	return out.Body, nil
}

// ReadHead implements Storage with a ranged GET.
func (s *S3) ReadHead(ctx context.Context, key string, n int64) ([]byte, error) {
	out, err := s.cli.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), Range: aws.String("bytes=0-" + strconv.FormatInt(n-1, 10))})
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = out.Body.Close() }()
	return io.ReadAll(io.LimitReader(out.Body, n))
}

// Stat implements Storage.
func (s *S3) Stat(ctx context.Context, key string) (Object, error) {
	out, err := s.cli.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return Object{}, mapErr(err)
	}
	return Object{Key: key, Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

// Copy implements Storage with a server-side copy (objects up to 5 GB).
func (s *S3) Copy(ctx context.Context, src, dst string) error {
	// Keys are built by Key and ValidKey: apart from the slashes they need no escaping beyond PathEscape.
	parts := strings.Split(s.bucket+"/"+src, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	_, err := s.cli.CopyObject(ctx, &s3.CopyObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(dst), CopySource: aws.String(strings.Join(parts, "/"))})
	return mapErr(err)
}

// Delete implements Storage.
func (s *S3) Delete(ctx context.Context, key string) error {
	_, err := s.cli.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	return mapErr(err)
}

// maxPresign is the SigV4 limit.
const maxPresign = 7 * 24 * time.Hour

func clampTTL(ttl time.Duration) time.Duration {
	switch {
	case ttl <= 0:
		return 15 * time.Minute
	case ttl > maxPresign:
		return maxPresign
	}
	return ttl
}

// PresignGet implements Storage (SigV4 query signature, no network call).
func (s *S3) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	req, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}, s3.WithPresignExpires(clampTTL(ttl)))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// PresignPut implements Storage. Content-Type and Content-Length are signed, so the upload must match the declaration.
func (s *S3) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, map[string]string, error) {
	req, err := s.presign.PresignPutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key), ContentType: aws.String(contentType),
		ContentLength: aws.Int64(size)}, s3.WithPresignExpires(clampTTL(ttl)))
	if err != nil {
		return "", nil, err
	}
	headers := map[string]string{}
	for k, v := range req.SignedHeader {
		switch strings.ToLower(k) {
		case "host", "content-length": // set by the HTTP client itself
		default:
			if len(v) > 0 {
				headers[http.CanonicalHeaderKey(k)] = v[0]
			}
		}
	}
	return req.URL, headers, nil
}
