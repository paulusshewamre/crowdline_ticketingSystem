package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"crowdline/backend/internal/domain"
)

type mockS3Object struct {
	data         []byte
	contentType  string
	lastModified time.Time
}

type mockR2Client struct {
	mu           sync.Mutex
	objects      map[string]mockS3Object
	uploads      map[string]map[int32][]byte
	uploadSeq    int
	aborted      []string
	deletedCalls []string
	headErr      error
	putErr       error
	getErr       error
	delErr       error
	listErr      error
	listPageSize int
}

func newMockR2Client() *mockR2Client {
	return &mockR2Client{
		objects: make(map[string]mockS3Object),
		uploads: make(map[string]map[int32][]byte),
	}
}

func s3NotFoundErr() error {
	return &smithyhttp.ResponseError{
		Response: &smithyhttp.Response{Response: &http.Response{StatusCode: http.StatusNotFound}},
		Err:      &types.NoSuchKey{Message: aws.String("not found")},
	}
}

func s3PreconditionFailedErr() error {
	return &smithyhttp.ResponseError{
		Response: &smithyhttp.Response{Response: &http.Response{StatusCode: http.StatusPreconditionFailed}},
		Err:      errors.New("PreconditionFailed"),
	}
}

func (m *mockR2Client) HeadObject(ctx context.Context, params *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.headErr != nil {
		return nil, m.headErr
	}
	obj, ok := m.objects[aws.ToString(params.Key)]
	if !ok {
		return nil, s3NotFoundErr()
	}
	return &s3.HeadObjectOutput{
		ContentLength: aws.Int64(int64(len(obj.data))),
		ContentType:   aws.String(obj.contentType),
	}, nil
}

func (m *mockR2Client) PutObject(ctx context.Context, params *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var payload []byte
	if params.Body != nil {
		var err error
		payload, err = io.ReadAll(params.Body)
		if err != nil {
			return nil, err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.putErr != nil {
		return nil, m.putErr
	}
	key := aws.ToString(params.Key)
	if aws.ToString(params.IfNoneMatch) == "*" {
		if _, exists := m.objects[key]; exists {
			return nil, s3PreconditionFailedErr()
		}
	}
	m.objects[key] = mockS3Object{
		data:         payload,
		contentType:  aws.ToString(params.ContentType),
		lastModified: time.Now().UTC(),
	}
	return &s3.PutObjectOutput{}, nil
}

func (m *mockR2Client) CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.uploadSeq++
	uid := "mpu-" + string(rune('0'+m.uploadSeq))
	m.uploads[uid] = make(map[int32][]byte)
	return &s3.CreateMultipartUploadOutput{
		Bucket:   params.Bucket,
		Key:      params.Key,
		UploadId: aws.String(uid),
	}, nil
}

func (m *mockR2Client) UploadPart(ctx context.Context, params *s3.UploadPartInput, _ ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	partBytes, err := io.ReadAll(params.Body)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	parts, ok := m.uploads[aws.ToString(params.UploadId)]
	if !ok {
		return nil, errors.New("unknown upload id")
	}
	partNum := aws.ToInt32(params.PartNumber)
	parts[partNum] = partBytes
	return &s3.UploadPartOutput{ETag: aws.String("etag-part")}, nil
}

func (m *mockR2Client) CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, _ ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	uid := aws.ToString(params.UploadId)
	parts, ok := m.uploads[uid]
	if !ok {
		return nil, errors.New("unknown upload id")
	}
	var buf bytes.Buffer
	if params.MultipartUpload != nil {
		for _, p := range params.MultipartUpload.Parts {
			buf.Write(parts[aws.ToInt32(p.PartNumber)])
		}
	}
	m.objects[aws.ToString(params.Key)] = mockS3Object{
		data:         buf.Bytes(),
		lastModified: time.Now().UTC(),
	}
	delete(m.uploads, uid)
	return &s3.CompleteMultipartUploadOutput{}, nil
}

func (m *mockR2Client) AbortMultipartUpload(_ context.Context, params *s3.AbortMultipartUploadInput, _ ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	uid := aws.ToString(params.UploadId)
	m.aborted = append(m.aborted, uid)
	delete(m.uploads, uid)
	return &s3.AbortMultipartUploadOutput{}, nil
}

func (m *mockR2Client) GetObject(ctx context.Context, params *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.getErr != nil {
		return nil, m.getErr
	}
	obj, ok := m.objects[aws.ToString(params.Key)]
	if !ok {
		return nil, s3NotFoundErr()
	}
	cp := append([]byte(nil), obj.data...)
	return &s3.GetObjectOutput{
		Body:          io.NopCloser(bytes.NewReader(cp)),
		ContentLength: aws.Int64(int64(len(cp))),
		ContentType:   aws.String(obj.contentType),
	}, nil
}

func (m *mockR2Client) DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.delErr != nil {
		return nil, m.delErr
	}
	key := aws.ToString(params.Key)
	m.deletedCalls = append(m.deletedCalls, key)
	delete(m.objects, key)
	return &s3.DeleteObjectOutput{}, nil
}

func (m *mockR2Client) ListObjectsV2(ctx context.Context, params *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listErr != nil {
		return nil, m.listErr
	}

	keys := make([]string, 0, len(m.objects))
	for k := range m.objects {
		keys = append(keys, k)
	}
	// Preserve deterministic page slices using a stable order.
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}

	start := 0
	if token := aws.ToString(params.ContinuationToken); token != "" {
		for idx, k := range keys {
			if k == token {
				start = idx
				break
			}
		}
	}

	limit := m.listPageSize
	if limit <= 0 {
		limit = len(keys)
	}
	end := start + limit
	if end > len(keys) {
		end = len(keys)
	}

	contents := make([]types.Object, 0, end-start)
	for _, k := range keys[start:end] {
		obj := m.objects[k]
		ts := obj.lastModified
		contents = append(contents, types.Object{
			Key:          aws.String(k),
			LastModified: &ts,
			Size:         aws.Int64(int64(len(obj.data))),
		})
	}

	truncated := end < len(keys)
	var nextToken *string
	if truncated {
		nextToken = aws.String(keys[end])
	}

	return &s3.ListObjectsV2Output{
		Contents:              contents,
		IsTruncated:           aws.Bool(truncated),
		NextContinuationToken: nextToken,
	}, nil
}

type mockR2Presigner struct {
	gotKey     string
	gotExpires time.Duration
	url        string
	err        error
}

func (p *mockR2Presigner) PresignGetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.PresignOptions)) (*v4.PresignedHTTPRequest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts := s3.PresignOptions{}
	for _, fn := range optFns {
		fn(&opts)
	}
	p.gotKey = aws.ToString(params.Key)
	p.gotExpires = opts.Expires
	if p.err != nil {
		return nil, p.err
	}
	return &v4.PresignedHTTPRequest{URL: p.url}, nil
}

func TestNewManagedStorageProviderSelection(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	localDir := filepath.Join(t.TempDir(), "uploads")
	localSvc, err := NewManagedStorage(ctx, ProviderConfig{
		Provider: "",
		LocalDir: localDir,
	})
	if err != nil {
		t.Fatalf("expected default local storage to initialize, got %v", err)
	}
	if _, ok := localSvc.(*LocalStorageService); !ok {
		t.Fatalf("expected *LocalStorageService, got %T", localSvc)
	}

	// Selecting R2 must succeed even when LocalDir points to a non-existent/read-only path.
	impossibleLocalDir := filepath.Join(string([]byte{0}), "var", "task", "uploads")
	r2Svc, err := NewManagedStorage(ctx, ProviderConfig{
		Provider: "r2",
		LocalDir: impossibleLocalDir,
		R2: R2Config{
			AccountID:       "acct-123",
			AccessKeyID:     "access-key-id",
			SecretAccessKey: "super-secret-value",
			BucketName:      "daftech-prod",
		},
	})
	if err != nil {
		t.Fatalf("expected R2 storage to initialize without touching local filesystem, got %v", err)
	}
	r2Typed, ok := r2Svc.(*R2StorageService)
	if !ok {
		t.Fatalf("expected *R2StorageService, got %T", r2Svc)
	}
	if r2Typed.Endpoint() != "https://acct-123.r2.cloudflarestorage.com" {
		t.Fatalf("unexpected R2 endpoint: %q", r2Typed.Endpoint())
	}
	if r2Typed.Bucket() != "daftech-prod" {
		t.Fatalf("unexpected R2 bucket: %q", r2Typed.Bucket())
	}

	if _, err := NewManagedStorage(ctx, ProviderConfig{Provider: "gcs"}); err == nil {
		t.Fatal("expected unsupported provider error")
	}
}

func TestNewR2StorageServiceValidationAndSecretSafety(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	cases := []struct {
		name    string
		cfg     R2Config
		wantSub string
	}{
		{
			name:    "missing access key",
			cfg:     R2Config{SecretAccessKey: "secret-123", BucketName: "bkt", AccountID: "acc"},
			wantSub: "R2_ACCESS_KEY_ID",
		},
		{
			name:    "missing secret key",
			cfg:     R2Config{AccessKeyID: "ak-123", BucketName: "bkt", AccountID: "acc"},
			wantSub: "R2_SECRET_ACCESS_KEY",
		},
		{
			name:    "missing bucket",
			cfg:     R2Config{AccessKeyID: "ak-123", SecretAccessKey: "secret-123", AccountID: "acc"},
			wantSub: "R2_BUCKET_NAME",
		},
		{
			name:    "invalid bucket slash",
			cfg:     R2Config{AccessKeyID: "ak-123", SecretAccessKey: "secret-123", BucketName: "bad/bucket", AccountID: "acc"},
			wantSub: "R2_BUCKET_NAME",
		},
		{
			name:    "missing account and endpoint",
			cfg:     R2Config{AccessKeyID: "ak-123", SecretAccessKey: "secret-123", BucketName: "bkt"},
			wantSub: "R2_ACCOUNT_ID or R2_ENDPOINT",
		},
		{
			name:    "http endpoint rejected when AllowInsecureHTTP=false",
			cfg:     R2Config{AccessKeyID: "ak-123", SecretAccessKey: "secret-123", BucketName: "bkt", Endpoint: "http://minio.local"},
			wantSub: "https",
		},
		{
			name:    "endpoint with bucket path rejected",
			cfg:     R2Config{AccessKeyID: "ak-123", SecretAccessKey: "secret-123", BucketName: "daftech-uploads", Endpoint: "https://acct.r2.cloudflarestorage.com/daftech-uploads"},
			wantSub: "base origin URL",
		},
		{
			name:    "public base url with query rejected",
			cfg:     R2Config{AccessKeyID: "ak-123", SecretAccessKey: "secret-123", BucketName: "bkt", AccountID: "acc", PublicBaseURL: "https://cdn.example.com?foo=bar"},
			wantSub: "R2_PUBLIC_BASE_URL",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewR2StorageService(ctx, tc.cfg)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("expected error containing %q, got %v", tc.wantSub, err)
			}
			if tc.cfg.SecretAccessKey != "" && strings.Contains(err.Error(), tc.cfg.SecretAccessKey) {
				t.Fatalf("error leaked secret access key: %v", err)
			}
		})
	}
}

func TestR2StorageServiceSaveOpenDeleteAndMultipartStreaming(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	client := newMockR2Client()
	svc, err := NewR2StorageServiceWithClient("daftech-test", "", client, nil, nil)
	if err != nil {
		t.Fatalf("NewR2StorageServiceWithClient: %v", err)
	}

	// 1. Single-part upload, Content-Type inference, and no-overwrite check
	pdf := []byte("%PDF-1.7\n1 0 obj<<>>endobj\n")
	docKey := "550e8400-e29b-41d4-a716-446655440000.pdf"
	written, err := svc.Save(ctx, docKey, bytes.NewReader(pdf))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if written != int64(len(pdf)) {
		t.Fatalf("expected %d bytes written, got %d", len(pdf), written)
	}
	if client.objects[docKey].contentType != "application/pdf" {
		t.Fatalf("expected application/pdf content type, got %q", client.objects[docKey].contentType)
	}

	if _, err := svc.Save(ctx, docKey, bytes.NewReader(pdf)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate key, got %v", err)
	}

	// Race-condition simulation: HeadObject misses, PutObject returns 412 PreconditionFailed
	client.mu.Lock()
	client.objects["race-key.png"] = mockS3Object{data: []byte("existing"), lastModified: time.Now().UTC()}
	client.headErr = s3NotFoundErr()
	client.mu.Unlock()
	if _, err := svc.Save(ctx, "race-key.png", bytes.NewReader([]byte("new"))); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict on 412 PreconditionFailed, got %v", err)
	}
	client.mu.Lock()
	client.headErr = nil
	client.mu.Unlock()

	// 2. Open returns exact bytes and ErrNotFound when missing
	rc, err := svc.Open(ctx, docKey)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil || !bytes.Equal(got, pdf) {
		t.Fatalf("Open content mismatch: err=%v len=%d", err, len(got))
	}

	if _, err := svc.Open(ctx, "missing.pdf"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing key, got %v", err)
	}

	// 3. Delete removes object and is idempotent
	if err := svc.Delete(ctx, docKey); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := svc.Delete(ctx, docKey); err != nil {
		t.Fatalf("second idempotent Delete: %v", err)
	}
	if _, err := svc.Open(ctx, docKey); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}

	// 4. Multipart streaming (>5 MiB) succeeds without loading whole payload upfront
	largeSize := int((6 << 20) + 123)
	largePayload := bytes.Repeat([]byte("A"), largeSize)
	largeKey := "events/evt-1/documents/large.pdf"
	writtenLarge, err := svc.Save(ctx, largeKey, bytes.NewReader(largePayload))
	if err != nil {
		t.Fatalf("Save(>5MiB multipart): %v", err)
	}
	if writtenLarge != int64(largeSize) {
		t.Fatalf("expected %d written bytes, got %d", largeSize, writtenLarge)
	}
	if len(client.objects[largeKey].data) != largeSize {
		t.Fatalf("stored multipart size mismatch: got %d, want %d", len(client.objects[largeKey].data), largeSize)
	}

	// 5. Oversized stream with ValidateDocumentUpload aborts multipart upload and returns ErrPayloadTooLarge
	oversizedStream := io.MultiReader(
		bytes.NewReader(pdf),
		io.LimitReader(zeroReader{}, MaxDocumentBytes),
	)
	validated, err := ValidateDocumentUpload("oversize.pdf", UnknownDeclaredSize, oversizedStream)
	if err != nil {
		t.Fatalf("ValidateDocumentUpload: %v", err)
	}
	_, saveErr := svc.Save(ctx, "events/evt-1/documents/oversize.pdf", validated.Reader)
	if !errors.Is(saveErr, domain.ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge on stream overflow, got %v", saveErr)
	}
	if len(client.aborted) == 0 {
		t.Fatal("expected failed multipart upload to be aborted")
	}

	// 6. Invalid storage keys and cancelled contexts are rejected
	badKeys := []string{"", "../escape.pdf", "/etc/passwd", `sub\file.pdf`, "trailing/", "bad\x00.pdf"}
	for _, bad := range badKeys {
		if _, err := svc.Save(ctx, bad, bytes.NewReader(pdf)); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Save(%q): expected ErrValidation, got %v", bad, err)
		}
		if _, err := svc.Open(ctx, bad); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Open(%q): expected ErrValidation, got %v", bad, err)
		}
		if err := svc.Delete(ctx, bad); !errors.Is(err, domain.ErrValidation) {
			t.Errorf("Delete(%q): expected ErrValidation, got %v", bad, err)
		}
	}

	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.Save(cancelledCtx, "k.pdf", bytes.NewReader(pdf)); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on Save, got %v", err)
	}
	if _, err := svc.Open(cancelledCtx, "k.pdf"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on Open, got %v", err)
	}
	if err := svc.Delete(cancelledCtx, "k.pdf"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on Delete, got %v", err)
	}
}

func TestR2StorageServiceErrorHandling(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	client := newMockR2Client()
	svc, err := NewR2StorageServiceWithClient("daftech-test", "", client, nil, nil)
	if err != nil {
		t.Fatalf("NewR2StorageServiceWithClient: %v", err)
	}

	boom := errors.New("upstream network error")
	client.headErr = boom
	if _, err := svc.Save(ctx, "doc.pdf", bytes.NewReader([]byte("%PDF-1.7"))); err == nil || !strings.Contains(err.Error(), "upstream network error") {
		t.Fatalf("expected HeadObject error propagation, got %v", err)
	}
	client.headErr = nil

	client.getErr = boom
	if _, err := svc.Open(ctx, "doc.pdf"); err == nil || !strings.Contains(err.Error(), "upstream network error") {
		t.Fatalf("expected GetObject error propagation, got %v", err)
	}
	client.getErr = nil

	client.delErr = boom
	if err := svc.Delete(ctx, "doc.pdf"); err == nil || !strings.Contains(err.Error(), "upstream network error") {
		t.Fatalf("expected DeleteObject error propagation, got %v", err)
	}
	client.delErr = nil

	client.listErr = boom
	if _, err := svc.ListKeysOlderThan(ctx, time.Hour); err == nil || !strings.Contains(err.Error(), "upstream network error") {
		t.Fatalf("expected ListObjectsV2 error propagation, got %v", err)
	}
}

func TestR2StorageServiceListKeysOlderThanPagination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	client := newMockR2Client()
	client.listPageSize = 2
	client.objects["events/e1/images/old1.png"] = mockS3Object{lastModified: now.Add(-30 * time.Hour)}
	client.objects["events/e1/documents/old2.pdf"] = mockS3Object{lastModified: now.Add(-25 * time.Hour)}
	client.objects["events/e1/images/fresh.png"] = mockS3Object{lastModified: now.Add(-2 * time.Hour)}
	client.objects["events/e1/"] = mockS3Object{lastModified: now.Add(-40 * time.Hour)} // directory marker skipped
	client.objects["../escape.pdf"] = mockS3Object{lastModified: now.Add(-40 * time.Hour)}

	svc, err := NewR2StorageServiceWithClient("daftech-test", "", client, nil, nil)
	if err != nil {
		t.Fatalf("NewR2StorageServiceWithClient: %v", err)
	}
	svc.now = func() time.Time { return now }

	keys, err := svc.ListKeysOlderThan(ctx, 24*time.Hour)
	if err != nil {
		t.Fatalf("ListKeysOlderThan: %v", err)
	}
	if len(keys) != 2 || keys[0] != "events/e1/documents/old2.pdf" || keys[1] != "events/e1/images/old1.png" {
		t.Fatalf("unexpected aged keys: %v", keys)
	}

	if _, err := svc.ListKeysOlderThan(ctx, -time.Second); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for negative minAge, got %v", err)
	}
}

func TestR2StorageServicePublicURLAndPresignIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	client := newMockR2Client()
	presigner := &mockR2Presigner{url: "https://acct.r2.cloudflarestorage.com/daftech/doc.pdf?X-Amz-Signature=abc"}
	svc, err := NewR2StorageServiceWithClient("daftech-test", "https://media.daftech.et/", client, nil, presigner)
	if err != nil {
		t.Fatalf("NewR2StorageServiceWithClient: %v", err)
	}

	// Only approved event image keys get public CDN URLs.
	imgURL, ok := svc.PublicURL("events/evt-1/images/banner.webp")
	if !ok || imgURL != "https://media.daftech.et/events/evt-1/images/banner.webp" {
		t.Fatalf("expected public URL for event image, got ok=%v url=%q", ok, imgURL)
	}

	// Private organizer documents and event legal permits never get public URLs.
	privateKeys := []string{
		"550e8400-e29b-41d4-a716-446655440000.pdf",
		"events/evt-1/documents/permit.pdf",
		"../escape.png",
		"events/evt-1/other/file.png",
	}
	for _, k := range privateKeys {
		if url, hasPublic := svc.PublicURL(k); hasPublic || url != "" {
			t.Errorf("key %q must never expose a public URL, got %q", k, url)
		}
	}

	// Short-lived presigned URL works for private objects with bounded TTL.
	signed, err := svc.PresignGetURL(ctx, "550e8400-e29b-41d4-a716-446655440000.pdf", 5*time.Minute)
	if err != nil {
		t.Fatalf("PresignGetURL: %v", err)
	}
	if signed != presigner.url || presigner.gotExpires != 5*time.Minute {
		t.Fatalf("unexpected presign result: url=%q ttl=%v", signed, presigner.gotExpires)
	}

	if _, err := svc.PresignGetURL(ctx, "doc.pdf", 0); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for 0 TTL, got %v", err)
	}
	if _, err := svc.PresignGetURL(ctx, "doc.pdf", time.Hour); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for excessive TTL, got %v", err)
	}
	if _, err := svc.PresignGetURL(ctx, "../bad.pdf", time.Minute); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for bad key, got %v", err)
	}
}

type capturingHTTPClient struct {
	req *http.Request
}

func (c *capturingHTTPClient) Do(req *http.Request) (*http.Response, error) {
	c.req = req.Clone(req.Context())
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult></ListBucketResult>`)),
	}, nil
}

func TestNewR2StorageServiceClientConfigurationAndEnvIsolation(t *testing.T) {
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_DEFAULT_REGION", "eu-west-1")
	t.Setenv("AWS_ACCESS_KEY_ID", "aws-wrong-access-key")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-wrong-secret-key")
	t.Setenv("AWS_SESSION_TOKEN", "aws-wrong-session-token")
	t.Setenv("AWS_PROFILE", "nonexistent-profile")
	t.Setenv("AWS_ENDPOINT_URL", "https://s3.us-east-1.amazonaws.com")
	t.Setenv("AWS_ENDPOINT_URL_S3", "https://s3.us-east-1.amazonaws.com")
	t.Setenv("AWS_AUTH_SCHEME_PREFERENCE", "sigv4a")
	t.Setenv("AWS_USE_FIPS_ENDPOINT", "true")
	t.Setenv("AWS_USE_DUALSTACK_ENDPOINT", "true")

	ctx := context.Background()
	svc, err := NewR2StorageService(ctx, R2Config{
		AccountID:       "acct-r2-123",
		AccessKeyID:     "r2-test-key-id",
		SecretAccessKey: "r2-test-secret-key",
		BucketName:      "daftech-uploads",
	})
	if err != nil {
		t.Fatalf("NewR2StorageService: %v", err)
	}

	s3Client, ok := svc.client.(*s3.Client)
	if !ok {
		t.Fatalf("expected *s3.Client, got %T", svc.client)
	}

	opts := s3Client.Options()
	if opts.Region != "auto" {
		t.Fatalf("expected Region=auto, got %q", opts.Region)
	}
	if gotEndpoint := aws.ToString(opts.BaseEndpoint); gotEndpoint != "https://acct-r2-123.r2.cloudflarestorage.com" {
		t.Fatalf("unexpected BaseEndpoint: %q", gotEndpoint)
	}
	if opts.UsePathStyle {
		t.Fatal("expected UsePathStyle=false to match Cloudflare R2 official aws-sdk-go-v2 configuration")
	}

	creds, err := opts.Credentials.Retrieve(ctx)
	if err != nil {
		t.Fatalf("retrieve credentials: %v", err)
	}
	if creds.AccessKeyID != "r2-test-key-id" || creds.SecretAccessKey != "r2-test-secret-key" || creds.SessionToken != "" {
		t.Fatal("credentials did not match configured R2 static credentials")
	}

	capture := &capturingHTTPClient{}
	_, err = s3Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket: aws.String(svc.Bucket()),
	}, func(o *s3.Options) {
		o.HTTPClient = capture
	})
	if err != nil {
		t.Fatalf("ListObjectsV2 with capturing HTTPClient: %v", err)
	}
	if capture.req == nil {
		t.Fatal("expected HTTP request to be captured")
	}
	if capture.req.URL.Host != "daftech-uploads.acct-r2-123.r2.cloudflarestorage.com" {
		t.Fatalf("unexpected request host: %q", capture.req.URL.Host)
	}
	if capture.req.URL.Query().Get("list-type") != "2" {
		t.Fatalf("expected list-type=2 query parameter, got %q", capture.req.URL.RawQuery)
	}
	if capture.req.Header.Get("X-Amz-Security-Token") != "" {
		t.Fatal("unexpected AWS session token header on R2 request")
	}
	authHeader := capture.req.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "AWS4-HMAC-SHA256 Credential=r2-test-key-id/") || !strings.Contains(authHeader, "/auto/s3/aws4_request,") {
		t.Fatalf("unexpected SigV4 Authorization header: %q", authHeader)
	}
}
