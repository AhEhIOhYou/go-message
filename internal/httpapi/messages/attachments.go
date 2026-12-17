package messageshttp

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/AhEhIOhYou/go-message/internal/apperr"
	"github.com/AhEhIOhYou/go-message/internal/attachments"
	"github.com/AhEhIOhYou/go-message/internal/httpapi/httpx"
)

func UploadAttachment(logger *slog.Logger, service *attachments.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok {
			httpx.Unauthorized(logger, w, r)
			return
		}

		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" {
			httpx.RespondError(logger, w, r, "attachments.upload", &apperr.Error{
				Kind: apperr.Unsupported, Code: "unsupported_media_type",
				Message: "Content-Type must be multipart/form-data",
			})
			return
		}

		controller := http.NewResponseController(w)
		if err := controller.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
			httpx.RespondError(logger, w, r, "attachments.upload", err)
			return
		}
		defer controller.SetReadDeadline(time.Time{})

		r.Body = http.MaxBytesReader(w, r.Body, attachments.MaxBytes+(64<<10))
		if err := r.ParseMultipartForm(64 << 10); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				err = attachments.ErrTooLarge
			} else {
				err = attachments.ErrInvalid
			}
			httpx.RespondError(logger, w, r, "attachments.upload", err)
			return
		}
		defer r.MultipartForm.RemoveAll()

		files := r.MultipartForm.File["file"]
		if len(r.MultipartForm.File) != 1 || len(files) != 1 {
			httpx.RespondError(logger, w, r, "attachments.upload", attachments.ErrInvalid)
			return
		}
		if files[0].Size > attachments.MaxBytes {
			httpx.RespondError(logger, w, r, "attachments.upload", attachments.ErrTooLarge)
			return
		}

		content, err := files[0].Open()
		if err != nil {
			httpx.RespondError(logger, w, r, "attachments.upload", err)
			return
		}
		defer content.Close()

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		file, err := service.Upload(ctx, r.PathValue("chatID"), userID, files[0].Filename, content)
		if err != nil {
			httpx.RespondError(logger, w, r, "attachments.upload", err)
			return
		}
		httpx.RespondJSON(logger, w, r, http.StatusCreated, file)
	}
}

func DownloadAttachment(logger *slog.Logger, service *attachments.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := httpx.UserID(r.Context())
		if !ok {
			httpx.Unauthorized(logger, w, r)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		file, content, err := service.Open(
			ctx, r.PathValue("chatID"), userID, r.PathValue("attachmentID"),
		)
		if err != nil {
			httpx.RespondError(logger, w, r, "attachments.download", err)
			return
		}
		defer content.Close()

		disposition := "attachment"
		if file.ContentType != "application/octet-stream" {
			disposition = "inline"
		}
		w.Header().Set("Content-Type", file.ContentType)
		w.Header().Set("Content-Disposition",
			mime.FormatMediaType(disposition, map[string]string{"filename": file.Name}),
		)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-store")
		http.ServeContent(w, r, file.Name, time.Time{}, content)
	}
}
