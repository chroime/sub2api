package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestContentModerationRepositoryStoresFullRequestSeparately(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	full := `{"messages":[{"role":"user","content":"` + strings.Repeat("完整", 1000) + `TAIL"}]}`
	args := make([]driver.Value, 27)
	for i := range args {
		args[i] = sqlmock.AnyArg()
	}
	args[26] = full
	mock.ExpectQuery(`INSERT INTO content_moderation_logs[\s\S]*input_content`).WithArgs(args...).WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow(7, time.Now()))
	err = NewContentModerationRepository(db).CreateLog(context.Background(), &service.ContentModerationLog{InputExcerpt: "summary", InputContent: &full})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestContentModerationRepositoryGetLogInput(t *testing.T) {
	for _, full := range []any{nil, `{"system":"historical system","messages":[]}`} {
		t.Run(map[bool]string{true: "legacy", false: "full"}[full == nil], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			mock.ExpectQuery(`SELECT id, input_content FROM content_moderation_logs WHERE id = \$1`).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "input_content"}).AddRow(7, full))
			item, err := NewContentModerationRepository(db).GetLogInput(context.Background(), 7)
			require.NoError(t, err)
			require.Equal(t, int64(7), item.ID)
			if full == nil {
				require.Nil(t, item.InputContent)
			} else {
				require.Equal(t, full, *item.InputContent)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestContentModerationRepositoryGetLogInputMissing(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	mock.ExpectQuery(`SELECT id, input_content`).WithArgs(int64(123)).WillReturnError(sql.ErrNoRows)
	_, err = NewContentModerationRepository(db).GetLogInput(context.Background(), 123)
	require.True(t, errors.Is(err, service.ErrContentModerationLogNotFound))
	require.NoError(t, mock.ExpectationsWereMet())
}
