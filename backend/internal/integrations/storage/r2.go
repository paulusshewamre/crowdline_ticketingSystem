package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithy "github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"crowdline/backend/internal/domain"
)

const (
	r2PartSizeBytes         int64 = 5 << 20
	r2MaxPresignTTL               = 15 * time.Minute
	r2UploadFailAbortTimout       = 5 * time.Second
)

// R2Config configures the Cloudflare R2 S3-compatible object storage client.
type R2Config struct {
	AccountID         string
	AccessKeyID       string
	SecretAccessKey   string
	BucketName        string
	Endpoint          string
	PublicBaseURL     string
	AllowInsecureHTTP bool
}

// R2Client defines the S3-compatible operations used by R2StorageService.
type R2Client interface {
	transfermanager.S3APIClient
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

// R2Uploader defines streaming object uploads backed by transfermanager.
type R2Uploader interface {
	UploadObject(ctx context.Context, input *transfermanager.UploadObjectInput, opts ...func(*transfermanager.Options)) (*transfermanager.UploadObjectOutput, error)
}

// R2PresignClient generates short-lived presigned GET URLs for private R2 objects.
type R2PresignClient interface {
	PresignGetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error)
}

// R2StorageService stores objects in Cloudflare R2 via its S3-compatible API.
type R2StorageService struct {
	bucket        string
	endpoint      string
	publicBaseURL string
	client        R2Client
	uploader      R2Uploader
	presigner     R2PresignClient
	now           func() time.Time
}

// NewR2StorageService initializes a Cloudflare R2 storage service from validated configuration.
func NewR2StorageService(ctx context.Context, cfg R2Config) (*R2StorageService, error) {
	accessKeyID := strings.TrimSpace(cfg.AccessKeyID)
	secretAccessKey := strings.TrimSpace(cfg.SecretAccessKey)
	bucketName := strings.TrimSpace(cfg.BucketName)
	accountID := strings.TrimSpace(cfg.AccountID)
	rawEndpoint := strings.TrimSpace(cfg.Endpoint)
	rawPublicBase := strings.TrimSpace(cfg.PublicBaseURL)

	if accessKeyID == "" {
		return nil, fmt.Errorf("R2_ACCESS_KEY_ID is required")
	}
	if secretAccessKey == "" {
		return nil, fmt.Errorf("R2_SECRET_ACCESS_KEY is required")
	}
	if bucketName == "" {
		return nil, fmt.Errorf("R2_BUCKET_NAME is required")
	}
	if strings.ContainsAny(bucketName, "/\\ \t\r\n") {
		return nil, fmt.Errorf("R2_BUCKET_NAME must be a valid bucket name without slashes or whitespace")
	}

	var endpoint string
	if rawEndpoint != "" {
		parsed, err := normalizeR2URL("R2_ENDPOINT", rawEndpoint, cfg.AllowInsecureHTTP)
		if err != nil {
			return nil, err
		}
		if u, parseErr := url.Parse(parsed); parseErr != nil || (u.Path != "" && u.Path != "/") {
			return nil, fmt.Errorf("R2_ENDPOINT must be a base origin URL without a bucket path")
		}
		endpoint = parsed
	} else {
		if accountID == "" {
			return nil, fmt.Errorf("R2_ACCOUNT_ID or R2_ENDPOINT is required")
		}
		if strings.ContainsAny(accountID, "/\\ \t\r\n") {
			return nil, fmt.Errorf("R2_ACCOUNT_ID must not contain slashes or whitespace")
		}
		endpoint = fmt.Sprintf("https://%s.r2.cloudflarestorage.com", accountID)
	}

	var publicBaseURL string
	if rawPublicBase != "" {
		parsed, err := normalizeR2URL("R2_PUBLIC_BASE_URL", rawPublicBase, cfg.AllowInsecureHTTP)
		if err != nil {
			return nil, err
		}
		publicBaseURL = parsed
	}

	httpClient := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       90 * time.Second,
			MaxIdleConns:          32,
		},
	}

	// Construct an isolated aws.Config rather than LoadDefaultConfig so ambient
	// AWS_* environment variables (e.g., Lambda/Vercel runtime AWS_REGION,
	// AWS_ACCESS_KEY_ID, AWS_SESSION_TOKEN, AWS_PROFILE, or auth/endpoint
	// overrides) and ~/.aws files cannot interfere with R2 signing.
	awsCfg := aws.Config{
		Region:                     "auto",
		Credentials:                credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, ""),
		HTTPClient:                 httpClient,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})

	uploader := newR2TransferUploader(client)
	presigner := s3.NewPresignClient(client)

	return &R2StorageService{
		bucket:        bucketName,
		endpoint:      endpoint,
		publicBaseURL: publicBaseURL,
		client:        client,
		uploader:      uploader,
		presigner:     presigner,
		now:           time.Now,
	}, nil
}

// NewR2StorageServiceWithClient constructs an R2StorageService with injected S3 client dependencies (primarily for testing).
func NewR2StorageServiceWithClient(
	bucketName string,
	publicBaseURL string,
	client R2Client,
	uploader R2Uploader,
	presigner R2PresignClient,
) (*R2StorageService, error) {
	bucket := strings.TrimSpace(bucketName)
	if bucket == "" {
		return nil, fmt.Errorf("R2_BUCKET_NAME is required")
	}
	if client == nil {
		return nil, fmt.Errorf("R2 client cannot be nil")
	}

	var normalizedPublic string
	if strings.TrimSpace(publicBaseURL) != "" {
		parsed, err := normalizeR2URL("R2_PUBLIC_BASE_URL", publicBaseURL, true)
		if err != nil {
			return nil, err
		}
		normalizedPublic = parsed
	}

	if uploader == nil {
		uploader = newR2TransferUploader(client)
	}

	return &R2StorageService{
		bucket:        bucket,
		publicBaseURL: normalizedPublic,
		client:        client,
		uploader:      uploader,
		presigner:     presigner,
		now:           time.Now,
	}, nil
}

func newR2TransferUploader(client R2Client) *transfermanager.Client {
	return transfermanager.New(client, func(o *transfermanager.Options) {
		o.PartSizeBytes = r2PartSizeBytes
		o.MultipartUploadThreshold = r2PartSizeBytes
		o.Concurrency = 1
		o.FailTimeout = r2UploadFailAbortTimout
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	})
}

func normalizeR2URL(fieldName, raw string, allowHTTP bool) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%s must be a valid URL without query or fragment", fieldName)
	}
	if allowHTTP {
		if parsed.Scheme != "http" && parsed.Scheme != "https" {
			return "", fmt.Errorf("%s must use http or https", fieldName)
		}
	} else if parsed.Scheme != "https" {
		return "", fmt.Errorf("%s must use https", fieldName)
	}
	return strings.TrimRight(strings.TrimSpace(raw), "/"), nil
}

// Endpoint returns the configured R2 S3 API endpoint without exposing credentials.
func (s *R2StorageService) Endpoint() string {
	return s.endpoint
}

// Bucket returns the configured R2 bucket name.
func (s *R2StorageService) Bucket() string {
	return s.bucket
}

// Save streams r to R2 under key using bounded-memory multipart/single-part upload
// and enforces no-overwrite semantics (returning domain.ErrConflict if key already exists).
func (s *R2StorageService) Save(ctx context.Context, key string, r io.Reader) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if r == nil {
		return 0, domain.NewError(domain.ErrValidation, "EMPTY_UPLOAD", "Upload stream cannot be nil", nil)
	}

	safeKey, err := validateStorageKey(key)
	if err != nil {
		return 0, err
	}

	_, headErr := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(safeKey),
	})
	if headErr == nil {
		return 0, domain.NewError(domain.ErrConflict, "STORAGE_KEY_EXISTS", "A file already exists for this storage key", nil)
	}
	if !isR2NotFoundError(headErr) {
		return 0, fmt.Errorf("check target storage key in R2: %w", headErr)
	}

	cr := &countingReader{r: r}
	input := &transfermanager.UploadObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(safeKey),
		Body:        cr,
		IfNoneMatch: aws.String("*"),
	}
	if ct := contentTypeForStorageKey(safeKey); ct != "" {
		input.ContentType = aws.String(ct)
	}

	if _, err := s.uploader.UploadObject(ctx, input); err != nil {
		if cr.readErr != nil {
			var domErr *domain.Error
			if errors.As(cr.readErr, &domErr) {
				return 0, cr.readErr
			}
		}
		if isR2ConflictError(err) {
			return 0, domain.NewError(domain.ErrConflict, "STORAGE_KEY_EXISTS", "A file already exists for this storage key", nil)
		}
		return 0, fmt.Errorf("upload object to R2: %w", err)
	}

	return cr.written, nil
}

// Open opens a streaming reader for key from Cloudflare R2.
func (s *R2StorageService) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	safeKey, err := validateStorageKey(key)
	if err != nil {
		return nil, err
	}

	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(safeKey),
	})
	if err != nil {
		if isR2NotFoundError(err) {
			return nil, domain.NewError(domain.ErrNotFound, "FILE_NOT_FOUND", "Stored document could not be found", nil)
		}
		return nil, fmt.Errorf("open stored object from R2: %w", err)
	}
	if out == nil || out.Body == nil {
		return nil, domain.NewError(domain.ErrNotFound, "FILE_NOT_FOUND", "Stored document could not be found", nil)
	}

	return out.Body, nil
}

// Delete removes key from R2. Missing objects are treated idempotently (nil error).
func (s *R2StorageService) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	safeKey, err := validateStorageKey(key)
	if err != nil {
		return err
	}

	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(safeKey),
	})
	if err != nil && !isR2NotFoundError(err) {
		return fmt.Errorf("delete stored object from R2: %w", err)
	}

	return nil
}

// ListKeysOlderThan enumerates valid storage keys in the bucket whose LastModified timestamp
// is at least minAge old, supporting paginated ListObjectsV2 responses for orphan reconciliation.
func (s *R2StorageService) ListKeysOlderThan(ctx context.Context, minAge time.Duration) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if minAge < 0 {
		return nil, domain.NewError(domain.ErrValidation, "INVALID_MIN_AGE", "minAge cannot be negative", nil)
	}

	cutoff := s.now().UTC().Add(-minAge)
	var keys []string
	var continuationToken *string

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		out, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(s.bucket),
			ContinuationToken: continuationToken,
		})
		if err != nil {
			return nil, fmt.Errorf("list R2 storage keys: %w", err)
		}

		for _, obj := range out.Contents {
			rawKey := aws.ToString(obj.Key)
			if rawKey == "" || strings.HasSuffix(rawKey, "/") {
				continue
			}
			safeKey, safeErr := validateStorageKey(rawKey)
			if safeErr != nil {
				continue
			}
			if obj.LastModified == nil || obj.LastModified.UTC().After(cutoff) {
				continue
			}
			keys = append(keys, safeKey)
		}

		if !aws.ToBool(out.IsTruncated) || aws.ToString(out.NextContinuationToken) == "" {
			break
		}
		continuationToken = out.NextContinuationToken
	}

	sort.Strings(keys)
	return keys, nil
}

// PublicURL returns the public CDN URL for approved promotional event image keys when R2_PUBLIC_BASE_URL
// is configured. Private organizer documents, event permits, and unrecognized keys always return ("", false).
func (s *R2StorageService) PublicURL(key string) (string, bool) {
	if s.publicBaseURL == "" {
		return "", false
	}

	safeKey, err := validateStorageKey(key)
	if err != nil || !isPublicEventImageKey(safeKey) {
		return "", false
	}

	segments := strings.Split(safeKey, "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return s.publicBaseURL + "/" + strings.Join(segments, "/"), true
}

// PresignGetURL generates a short-lived presigned GET URL for private R2 object access.
func (s *R2StorageService) PresignGetURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	safeKey, err := validateStorageKey(key)
	if err != nil {
		return "", err
	}
	if ttl <= 0 || ttl > r2MaxPresignTTL {
		return "", domain.NewError(domain.ErrValidation, "INVALID_PRESIGN_TTL", "Presign TTL must be between 1s and 15m", nil)
	}
	if s.presigner == nil {
		return "", fmt.Errorf("R2 presigner is not configured")
	}

	req, err := s.presigner.PresignGetObject(
		ctx,
		&s3.GetObjectInput{
			Bucket: aws.String(s.bucket),
			Key:    aws.String(safeKey),
		},
		s3.WithPresignExpires(ttl),
	)
	if err != nil {
		return "", fmt.Errorf("presign R2 object URL: %w", err)
	}

	return req.URL, nil
}

func isPublicEventImageKey(key string) bool {
	parts := strings.Split(key, "/")
	return len(parts) == 4 &&
		parts[0] == "events" &&
		parts[1] != "" &&
		parts[2] == "images" &&
		parts[3] != ""
}

func contentTypeForStorageKey(key string) string {
	ext := strings.ToLower(filepath.Ext(key))
	if mimeType, ok := allowedDocumentExtensions[ext]; ok {
		return mimeType
	}
	if mimeType, ok := allowedImageExtensions[ext]; ok {
		return mimeType
	}
	return ""
}

func isR2NotFoundError(err error) bool {
	if err == nil {
		return false
	}
	var noSuchKey *types.NoSuchKey
	var notFound *types.NotFound
	if errors.As(err, &noSuchKey) || errors.As(err, &notFound) {
		return true
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		if code == "NotFound" || code == "NoSuchKey" || code == "404" {
			return true
		}
	}
	return false
}

func isR2ConflictError(err error) bool {
	if err == nil {
		return false
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) {
		status := respErr.HTTPStatusCode()
		if status == http.StatusPreconditionFailed || status == http.StatusConflict {
			return true
		}
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		code := apiErr.ErrorCode()
		if code == "PreconditionFailed" || code == "ConditionalRequestConflict" {
			return true
		}
	}
	return false
}

type countingReader struct {
	r       io.Reader
	written int64
	readErr error
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.written += int64(n)
	if err != nil && !errors.Is(err, io.EOF) {
		c.readErr = err
	}
	return n, err
}
