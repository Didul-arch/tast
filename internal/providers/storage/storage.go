// Package storage keeps uploaded files' bytes: in S3-compatible object storage (Garage on the VPS),
// or on local disk in dev when no bucket is configured.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"tast/internal/consts"
)

// S3 talks to one bucket. Objects stay private: the API streams them to members only.
type S3 struct {
	client *minio.Client
	bucket string
}

// NewS3 takes the endpoint as a URL, e.g. https://s3.didul.site.
func NewS3(endpoint, region, bucket, accessKey, secretKey string) (*S3, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("%s must be a URL like https://s3.example.com", consts.EnvS3Endpoint)
	}
	c, err := minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure:       u.Scheme == "https",
		Region:       region,
		BucketLookup: minio.BucketLookupPath, // works with any host name, no wildcard DNS needed
	})
	if err != nil {
		return nil, err
	}
	return &S3{client: c, bucket: bucket}, nil
}

func (s *S3) Put(ctx context.Context, key string, r io.Reader, size int64, mime string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{ContentType: mime})
	return err
}

func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := obj.Stat(); err != nil { // GetObject is lazy; surface a missing object now
		obj.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, consts.ErrNotFound
		}
		return nil, err
	}
	return obj, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

// Disk keeps objects under a folder. For dev only: it is not shared between servers.
type Disk struct{ dir string }

func NewDisk(dir string) *Disk { return &Disk{dir: dir} }

// path refuses keys that would leave the folder (keys are server-made, this is a backstop).
func (d *Disk) path(key string) (string, error) {
	p := filepath.Join(d.dir, filepath.FromSlash(key))
	if !strings.HasPrefix(p, filepath.Clean(d.dir)+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: bad object key", consts.ErrInvalidInput)
	}
	return p, nil
}

func (d *Disk) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	p, err := d.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(p)
		return err
	}
	return f.Close()
}

func (d *Disk) Get(_ context.Context, key string) (io.ReadCloser, error) {
	p, err := d.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, consts.ErrNotFound
	}
	return f, err
}

func (d *Disk) Delete(_ context.Context, key string) error {
	p, err := d.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
