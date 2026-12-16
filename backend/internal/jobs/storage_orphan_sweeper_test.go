package jobs

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"crowdline/backend/internal/integrations/storage"
)

type stubOrphanStore struct {
	mu       sync.Mutex
	agedKeys []string
	deleted  []string
}

func (s *stubOrphanStore) ListKeysOlderThan(_ context.Context, _ time.Duration) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := append([]string(nil), s.agedKeys...)
	return cp, nil
}

func (s *stubOrphanStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, key)
	return nil
}

type stubKeyLookup struct {
	referenced map[string]struct{}
	batches    [][]string
}

func (l *stubKeyLookup) FilterExistingKeys(_ context.Context, keys []string) (map[string]struct{}, error) {
	l.batches = append(l.batches, append([]string(nil), keys...))
	out := make(map[string]struct{})
	for _, k := range keys {
		if _, ok := l.referenced[k]; ok {
			out[k] = struct{}{}
		}
	}
	return out, nil
}

func TestStorageOrphanSweeperDeletesOnlyUnreferencedKeys(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	store := &stubOrphanStore{
		agedKeys: []string{"doc-1.pdf", "orphan-a.pdf", "img-1.png", "orphan-b.jpg"},
	}
	lookup := &stubKeyLookup{
		referenced: map[string]struct{}{
			"doc-1.pdf": {},
			"img-1.png": {},
		},
	}

	sweeper, err := NewStorageOrphanSweeper(store, lookup, 10*time.Millisecond, 24*time.Hour, 2)
	if err != nil {
		t.Fatalf("NewStorageOrphanSweeper: %v", err)
	}

	deleted, err := sweeper.SweepOnce(ctx)
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("expected 2 deleted orphans, got %d", deleted)
	}
	if len(lookup.batches) != 2 {
		t.Fatalf("expected 2 batches of size 2, got %d", len(lookup.batches))
	}
	if len(store.deleted) != 2 || store.deleted[0] != "orphan-a.pdf" || store.deleted[1] != "orphan-b.jpg" {
		t.Fatalf("unexpected deleted keys: %v", store.deleted)
	}
}

type mockSweeperR2Client struct {
	mu      sync.Mutex
	objects map[string]time.Time
	deleted []string
}

func (m *mockSweeperR2Client) PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	return &s3.PutObjectOutput{}, nil
}
func (m *mockSweeperR2Client) UploadPart(context.Context, *s3.UploadPartInput, ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
	return &s3.UploadPartOutput{}, nil
}
func (m *mockSweeperR2Client) CreateMultipartUpload(context.Context, *s3.CreateMultipartUploadInput, ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	return &s3.CreateMultipartUploadOutput{}, nil
}
func (m *mockSweeperR2Client) CompleteMultipartUpload(context.Context, *s3.CompleteMultipartUploadInput, ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	return &s3.CompleteMultipartUploadOutput{}, nil
}
func (m *mockSweeperR2Client) AbortMultipartUpload(context.Context, *s3.AbortMultipartUploadInput, ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	return &s3.AbortMultipartUploadOutput{}, nil
}
func (m *mockSweeperR2Client) GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return nil, &smithyhttp.ResponseError{Response: &smithyhttp.Response{Response: &http.Response{StatusCode: http.StatusNotFound}}}
}
func (m *mockSweeperR2Client) HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	return nil, &smithyhttp.ResponseError{Response: &smithyhttp.Response{Response: &http.Response{StatusCode: http.StatusNotFound}}}
}
func (m *mockSweeperR2Client) ListObjectsV2(_ context.Context, _ *s3.ListObjectsV2Input, _ ...func(*s3.Options)) (*s3.ListObjectsV2Output, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	contents := make([]types.Object, 0, len(m.objects))
	for k, ts := range m.objects {
		tCopy := ts
		contents = append(contents, types.Object{
			Key:          aws.String(k),
			LastModified: &tCopy,
		})
	}
	return &s3.ListObjectsV2Output{Contents: contents}, nil
}
func (m *mockSweeperR2Client) DeleteObject(_ context.Context, params *s3.DeleteObjectInput, _ ...func(*s3.Options)) (*s3.DeleteObjectOutput, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := aws.ToString(params.Key)
	m.deleted = append(m.deleted, key)
	delete(m.objects, key)
	return &s3.DeleteObjectOutput{}, nil
}

func TestStorageOrphanSweeperWorksWithR2StorageService(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	now := time.Now().UTC()
	r2Client := &mockSweeperR2Client{
		objects: map[string]time.Time{
			"events/e1/images/active.png":    now.Add(-48 * time.Hour),
			"events/e1/documents/orphan.pdf": now.Add(-48 * time.Hour),
			"events/e1/images/recent.png":    now.Add(-2 * time.Hour),
		},
	}

	r2Store, err := storage.NewR2StorageServiceWithClient("daftech-prod", "", r2Client, nil, nil)
	if err != nil {
		t.Fatalf("NewR2StorageServiceWithClient: %v", err)
	}

	lookup := &stubKeyLookup{
		referenced: map[string]struct{}{
			"events/e1/images/active.png": {},
		},
	}

	sweeper, err := NewStorageOrphanSweeper(r2Store, lookup, time.Minute, 24*time.Hour, 500)
	if err != nil {
		t.Fatalf("NewStorageOrphanSweeper: %v", err)
	}

	deleted, err := sweeper.SweepOnce(ctx)
	if err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 deleted orphan in R2, got %d", deleted)
	}
	if len(r2Client.deleted) != 1 || r2Client.deleted[0] != "events/e1/documents/orphan.pdf" {
		t.Fatalf("expected only orphan.pdf to be deleted, got %v", r2Client.deleted)
	}
	if _, ok := r2Client.objects["events/e1/images/active.png"]; !ok {
		t.Fatal("active referenced key should not be deleted")
	}
	if _, ok := r2Client.objects["events/e1/images/recent.png"]; !ok {
		t.Fatal("recent unaged key should not be deleted")
	}
}
