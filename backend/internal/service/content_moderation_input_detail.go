package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var ErrContentModerationLogNotFound = errors.New("content moderation log not found")

// ContentModerationLogInput is fetched separately so list responses stay small.
// A nil InputContent identifies a record without a full request snapshot.
type ContentModerationLogInput struct {
	ID           int64   `json:"id"`
	InputContent *string `json:"input_content"`
}

func (s *ContentModerationService) GetLogInput(ctx context.Context, id int64) (*ContentModerationLogInput, error) {
	if id <= 0 {
		return nil, infraerrors.BadRequest("INVALID_LOG_ID", "日志 ID 无效")
	}
	if s == nil || s.repo == nil {
		return nil, infraerrors.InternalServer("CONTENT_MODERATION_REPOSITORY_UNAVAILABLE", "内容审核日志仓储不可用")
	}
	item, err := s.repo.GetLogInput(ctx, id)
	if errors.Is(err, ErrContentModerationLogNotFound) {
		return nil, infraerrors.NotFound("CONTENT_MODERATION_LOG_NOT_FOUND", "内容审核记录不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("get content moderation input: %w", err)
	}
	return item, nil
}

func contentModerationRequestSnapshot(body []byte) *string {
	if len(body) == 0 {
		return nil
	}
	var content string
	if utf8.Valid(body) && json.Valid(body) {
		// Indent the original JSON without changing member names or values.
		// This also preserves duplicate members and exact numeric spelling.
		var formatted bytes.Buffer
		if err := json.Indent(&formatted, body, "", "  "); err != nil {
			return nil
		}
		content = formatted.String()
	} else if utf8.Valid(body) && !bytes.ContainsRune(body, '\x00') {
		content = string(body)
	} else {
		// Multipart uploads can contain arbitrary bytes. Preserve them losslessly
		// without sending invalid UTF-8/NUL bytes to a PostgreSQL TEXT column.
		encoded, _ := json.Marshal(struct {
			Encoding string `json:"encoding"`
			Body     string `json:"body"`
		}{Encoding: "base64", Body: base64.StdEncoding.EncodeToString(body)})
		content = string(encoded)
	}
	return &content
}

func contentModerationLogRequestSnapshot(input ContentModerationCheckInput) *string {
	if len(input.RequestBody) > 0 {
		return contentModerationRequestSnapshot(input.RequestBody)
	}
	return contentModerationRequestSnapshot(input.Body)
}
