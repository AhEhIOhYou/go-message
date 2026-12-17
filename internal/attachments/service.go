package attachments

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

const MaxBytes = 10 << 20

const (
	DiskStorage = "disk"
	S3Storage   = "s3"
)

var (
	uuidPattern = regexp.MustCompile(
		`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`,
	)
	ErrMissing = &apperr.Error{
		Kind: apperr.NotFound, Code: "attachment_not_found",
		Message: "attachment not found",
	}
	ErrTooLarge = &apperr.Error{
		Kind: apperr.TooLarge, Code: "attachment_too_large", Field: "file",
		Message: "file must be at most 10 MiB",
	}
	ErrInvalid = &apperr.Error{
		Kind: apperr.Validation, Code: "invalid_attachment", Field: "file",
		Message: "a non-empty file with a valid name is required",
	}
)

type File struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Storage     string `json:"-"`
}

type Repository interface {
	Reserve(ctx context.Context, chatID, userID, name, storage string) (string, error)
	MarkReady(ctx context.Context, file File) error
	Find(ctx context.Context, chatID, userID, id string) (File, error)
	Prune(ctx context.Context, remove func(id, storage string) error) error
}

type Content interface {
	io.ReadSeeker
	io.Closer
}

type Store interface {
	Put(context.Context, File, io.ReadSeeker) error
	Open(context.Context, File) (Content, error)
	Delete(context.Context, string) error
}

type Service struct {
	repo    Repository
	primary string
	stores  map[string]Store
}

func NewService(repo Repository, dir, primary string, remote Store) (*Service, error) {
	disk, err := newDiskStore(dir)
	if err != nil {
		return nil, err
	}
	stores := map[string]Store{DiskStorage: disk}
	if remote != nil {
		stores[S3Storage] = remote
	}
	if stores[primary] == nil {
		return nil, fmt.Errorf("attachment storage %q is not configured", primary)
	}
	return &Service{repo: repo, primary: primary, stores: stores}, nil
}

func (s *Service) Upload(
	ctx context.Context,
	chatID, userID, name string,
	src io.ReadSeeker,
) (File, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == "/" ||
		len(name) > 255 || !utf8.ValidString(name) ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return File{}, ErrInvalid
	}
	if !uuidPattern.MatchString(chatID) {
		return File{}, ErrMissing
	}

	size, err := src.Seek(0, io.SeekEnd)
	if err != nil {
		return File{}, fmt.Errorf("measure attachment: %w", err)
	}
	if size == 0 {
		return File{}, ErrInvalid
	}
	if size > MaxBytes {
		return File{}, ErrTooLarge
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return File{}, fmt.Errorf("rewind attachment: %w", err)
	}
	var prefix [512]byte
	n, err := io.ReadFull(src, prefix[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return File{}, fmt.Errorf("read attachment header: %w", err)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return File{}, fmt.Errorf("rewind attachment: %w", err)
	}

	contentType := http.DetectContentType(prefix[:n])
	switch contentType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		contentType = "application/octet-stream"
	}

	id, err := s.repo.Reserve(ctx, chatID, userID, name, s.primary)
	if err != nil {
		return File{}, err
	}
	file := File{ID: id, Name: name, ContentType: contentType, SizeBytes: size, Storage: s.primary}
	if err := s.stores[s.primary].Put(ctx, file, src); err != nil {
		return File{}, err
	}
	if err := s.repo.MarkReady(ctx, file); err != nil {
		return File{}, err
	}
	return file, nil
}

func (s *Service) Open(
	ctx context.Context, chatID, userID, id string,
) (File, Content, error) {
	if !uuidPattern.MatchString(chatID) || !uuidPattern.MatchString(id) {
		return File{}, nil, ErrMissing
	}

	file, err := s.repo.Find(ctx, chatID, userID, id)
	if err != nil {
		return File{}, nil, err
	}
	store := s.stores[file.Storage]
	if store == nil {
		return File{}, nil, fmt.Errorf("attachment storage %q is not configured", file.Storage)
	}
	content, err := store.Open(ctx, file)
	if err != nil {
		return File{}, nil, err
	}
	return file, content, nil
}

func (s *Service) Prune(ctx context.Context) error {
	return s.repo.Prune(ctx, func(id, storage string) error {
		store := s.stores[storage]
		if store == nil {
			return fmt.Errorf("attachment storage %q is not configured", storage)
		}
		return store.Delete(ctx, id)
	})
}
