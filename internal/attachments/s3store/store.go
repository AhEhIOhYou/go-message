package s3store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/AhEhIOhYou/go-message/internal/attachments"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type Store struct {
	client *s3.Client
	bucket string
}

func New(ctx context.Context, endpoint, bucket string, pathStyle bool) (*Store, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load S3 config: %w", err)
	}
	if cfg.Region == "" {
		return nil, errors.New("AWS_REGION is required for S3 attachments")
	}
	client := s3.NewFromConfig(cfg, func(opts *s3.Options) {
		if endpoint != "" {
			opts.BaseEndpoint = aws.String(endpoint)
		}
		opts.UsePathStyle = pathStyle
	})
	return &Store{client: client, bucket: bucket}, nil
}

func (s *Store) Put(ctx context.Context, file attachments.File, body io.ReadSeeker) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String("attachments/" + file.ID),
		Body: body, ContentLength: aws.Int64(file.SizeBytes), ContentType: aws.String(file.ContentType),
	})
	if err != nil {
		return fmt.Errorf("put S3 attachment: %w", err)
	}
	return nil
}

func (s *Store) Open(ctx context.Context, file attachments.File) (attachments.Content, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String("attachments/" + file.ID),
	})
	if err != nil {
		return nil, fmt.Errorf("get S3 attachment: %w", err)
	}
	defer out.Body.Close()

	temp, err := os.CreateTemp("", "messenger-attachment-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary download: %w", err)
	}
	content := temporaryContent{temp}
	size, err := io.Copy(temp, io.LimitReader(out.Body, file.SizeBytes+1))
	if err == nil && size != file.SizeBytes {
		err = fmt.Errorf("S3 attachment size is %d, expected %d", size, file.SizeBytes)
	}
	if err == nil {
		_, err = temp.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = content.Close()
		return nil, fmt.Errorf("stage S3 attachment: %w", err)
	}
	return content, nil
}

func (s *Store) Delete(ctx context.Context, id string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String("attachments/" + id),
	})
	if err != nil {
		return fmt.Errorf("delete S3 attachment: %w", err)
	}
	return nil
}

type temporaryContent struct{ *os.File }

func (c temporaryContent) Close() error {
	return errors.Join(c.File.Close(), os.Remove(c.Name()))
}
