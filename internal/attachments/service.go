package attachments

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
)

const MaxBytes = 10 << 20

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
}

type Repository interface {
	Reserve(ctx context.Context, chatID, userID, name string) (string, error)
	MarkReady(ctx context.Context, file File) error
	Find(ctx context.Context, chatID, userID, id string) (File, error)
	Prune(ctx context.Context, remove func(string) error) error
}

type Service struct {
	repo Repository
	dir  string
}

func NewService(repo Repository, dir string) (*Service, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create attachment directory: %w", err)
	}
	return &Service{repo: repo, dir: dir}, nil
}

func (s *Service) Upload(
	ctx context.Context,
	chatID, userID, name string,
	src io.Reader,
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

	id, err := s.repo.Reserve(ctx, chatID, userID, name)
	if err != nil {
		return File{}, err
	}

	reader := bufio.NewReader(io.LimitReader(src, MaxBytes+1))
	header, err := reader.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return File{}, fmt.Errorf("read attachment header: %w", err)
	}
	if len(header) == 0 {
		return File{}, ErrInvalid
	}

	contentType := http.DetectContentType(header)
	switch contentType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		contentType = "application/octet-stream"
	}

	path := filepath.Join(s.dir, id)
	tempPath := path + ".part"
	out, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return File{}, fmt.Errorf("create attachment file: %w", err)
	}
	defer os.Remove(tempPath)

	size, copyErr := io.Copy(out, reader)
	closeErr := out.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return File{}, fmt.Errorf("write attachment file: %w", err)
	}
	if size > MaxBytes {
		return File{}, ErrTooLarge
	}
	if err := os.Rename(tempPath, path); err != nil {
		return File{}, fmt.Errorf("finish attachment file: %w", err)
	}

	file := File{ID: id, Name: name, ContentType: contentType, SizeBytes: size}
	if err := s.repo.MarkReady(ctx, file); err != nil {
		return File{}, err
	}
	return file, nil
}

func (s *Service) Open(
	ctx context.Context, chatID, userID, id string,
) (File, *os.File, error) {
	if !uuidPattern.MatchString(chatID) || !uuidPattern.MatchString(id) {
		return File{}, nil, ErrMissing
	}

	file, err := s.repo.Find(ctx, chatID, userID, id)
	if err != nil {
		return File{}, nil, err
	}
	content, err := os.Open(filepath.Join(s.dir, file.ID))
	if err != nil {
		return File{}, nil, fmt.Errorf("open attachment file: %w", err)
	}
	return file, content, nil
}

func (s *Service) Prune(ctx context.Context) error {
	return s.repo.Prune(ctx, func(id string) error {
		path := filepath.Join(s.dir, id)
		for _, name := range []string{path, path + ".part"} {
			if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove expired attachment: %w", err)
			}
		}
		return nil
	})
}
