package minio

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/alexcao194/kairso/internal/config"
)

// Presigning must work offline (no bucket-location lookup through the public URL) and
// keep the public URL's path, e.g. the all-in-one image's /cdn route.
func TestPresignPutObjectOfflineWithPublicPath(t *testing.T) {
	c, err := NewClient(config.StorageConfig{
		Endpoint:        "127.0.0.1:1", // nothing listens here: any request would fail
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
		Bucket:          "kairso",
		PublicURL:       "https://app.example.com/cdn/",
		Region:          "us-east-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	c.bucketReady.Store(true) // skip the bucket check, which needs a server

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := c.PresignPutObject(ctx, PresignPutInput{ObjectName: "tasks/a b.png", Expires: time.Minute})
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	if !strings.HasPrefix(out.UploadURL, "https://app.example.com/cdn/kairso/tasks/a%20b.png?") {
		t.Errorf("upload URL = %s, want it under https://app.example.com/cdn/kairso/", out.UploadURL)
	}
	if !strings.Contains(out.UploadURL, "X-Amz-Signature=") {
		t.Errorf("upload URL is not signed: %s", out.UploadURL)
	}
	if out.FileURL != "https://app.example.com/cdn/kairso/tasks/a b.png" {
		t.Errorf("file URL = %s", out.FileURL)
	}
}
