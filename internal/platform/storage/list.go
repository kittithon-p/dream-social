package storage

import (
	"context"
	"io/fs"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Lister is implemented by drivers that can enumerate objects, which the cleanup of abandoned uploads needs.
type Lister interface {
	// List returns at most limit keys under prefix that were last written before the given time.
	List(ctx context.Context, prefix string, before time.Time, limit int) ([]string, error)
}

// List implements Lister.
func (l *Local) List(ctx context.Context, prefix string, before time.Time, limit int) ([]string, error) {
	var out []string
	err := fs.WalkDir(l.root.FS(), strings.TrimSuffix(prefix, "/"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			if d == nil {
				return fs.SkipAll // the prefix does not exist
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().Before(before) && ValidKey(p) {
			out = append(out, p)
		}
		if len(out) >= limit {
			return fs.SkipAll
		}
		return nil
	})
	return out, err
}

// List implements Lister.
func (s *S3) List(ctx context.Context, prefix string, before time.Time, limit int) ([]string, error) {
	var out []string
	pages := s3.NewListObjectsV2Paginator(s.cli, &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(prefix)})
	for pages.HasMorePages() && len(out) < limit {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return out, mapErr(err)
		}
		for _, o := range page.Contents {
			if o.LastModified != nil && o.LastModified.Before(before) && len(out) < limit {
				out = append(out, aws.ToString(o.Key))
			}
		}
	}
	return out, nil
}
