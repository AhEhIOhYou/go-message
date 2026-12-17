package attachments

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type diskStore struct{ dir string }

func newDiskStore(dir string) (*diskStore, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create attachment directory: %w", err)
	}
	return &diskStore{dir: dir}, nil
}

func (s *diskStore) Put(ctx context.Context, file File, src io.ReadSeeker) error {
	path := filepath.Join(s.dir, file.ID)
	tempPath := path + ".part"
	out, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create attachment file: %w", err)
	}
	defer os.Remove(tempPath)

	size, copyErr := io.Copy(out, io.LimitReader(src, file.SizeBytes+1))
	closeErr := out.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return fmt.Errorf("write attachment file: %w", err)
	}
	if size != file.SizeBytes {
		return fmt.Errorf("attachment size changed during write")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("finish attachment file: %w", err)
	}
	return nil
}

func (s *diskStore) Open(_ context.Context, file File) (Content, error) {
	content, err := os.Open(filepath.Join(s.dir, file.ID))
	if err != nil {
		return nil, fmt.Errorf("open attachment file: %w", err)
	}
	return content, nil
}

func (s *diskStore) Delete(_ context.Context, id string) error {
	path := filepath.Join(s.dir, id)
	for _, name := range []string{path, path + ".part"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove expired attachment: %w", err)
		}
	}
	return nil
}
