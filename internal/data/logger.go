package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/pplmx/caelum/internal/reqctx"
	gormlogger "gorm.io/gorm/logger"
)

const defaultSlowQueryThreshold = 200 * time.Millisecond

// gormLogger adapts GORM logging to structured slog records.
type gormLogger struct {
	logger        *slog.Logger
	level         gormlogger.LogLevel
	slowThreshold time.Duration
}

var _ gormlogger.Interface = (*gormLogger)(nil)

// ParamsFilter implements gorm.ParamsFilter and keeps SQL parameters
// parameterized. GORM otherwise interpolates every value before handing the
// query to the logger, and its dialect-specific quoting (for example SQLite's
// double-quoted string literals) cannot be redacted reliably after the fact.
func (l *gormLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

func newGormLogger(logger *slog.Logger) gormlogger.Interface {
	if logger == nil {
		logger = slog.Default()
	}
	return &gormLogger{
		logger:        logger.With(slog.String("component", "gorm")),
		level:         gormlogger.Warn,
		slowThreshold: defaultSlowQueryThreshold,
	}
}

func (l *gormLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	clone := *l
	clone.level = level
	return &clone
}

func (l *gormLogger) Info(ctx context.Context, msg string, data ...any) {
	if l.level >= gormlogger.Info {
		l.write(ctx, slog.LevelInfo, msg, data...)
	}
}

func (l *gormLogger) Warn(ctx context.Context, msg string, data ...any) {
	if l.level >= gormlogger.Warn {
		l.write(ctx, slog.LevelWarn, msg, data...)
	}
}

func (l *gormLogger) Error(ctx context.Context, msg string, data ...any) {
	if l.level >= gormlogger.Error {
		l.write(ctx, slog.LevelError, msg, data...)
	}
}

func (l *gormLogger) Trace(
	ctx context.Context,
	begin time.Time,
	fc func() (sql string, rowsAffected int64),
	err error,
) {
	if l.level <= gormlogger.Silent {
		return
	}

	elapsed := time.Since(begin)
	switch {
	case err != nil && l.level >= gormlogger.Error && !errors.Is(err, gormlogger.ErrRecordNotFound):
		sql, rows := fc()
		l.log(ctx, slog.LevelError, "sql query failed",
			slog.String("sql", redactSQL(sql)),
			slog.Int64("rows", rows),
			slog.Duration("elapsed", elapsed),
			slog.Any("error", err),
		)
	case elapsed > l.slowThreshold && l.level >= gormlogger.Warn:
		sql, rows := fc()
		l.log(ctx, slog.LevelWarn, "slow sql query",
			slog.String("sql", redactSQL(sql)),
			slog.Int64("rows", rows),
			slog.Duration("elapsed", elapsed),
		)
	case l.level >= gormlogger.Info:
		sql, rows := fc()
		l.log(ctx, slog.LevelDebug, "sql query",
			slog.String("sql", redactSQL(sql)),
			slog.Int64("rows", rows),
			slog.Duration("elapsed", elapsed),
		)
	}
}

// redactSQL replaces defensive single-quoted SQL string literals with
// placeholders. Normal GORM logging keeps parameters out of the interpolated
// SQL through ParamsFilter; this helper remains a fallback for literal SQL
// passed directly to the logger.
func redactSQL(query string) string {
	var b strings.Builder
	b.Grow(len(query))

	inQuote := false
	for i := 0; i < len(query); i++ {
		c := query[i]
		if c == '\'' {
			if inQuote && i+1 < len(query) && query[i+1] == '\'' {
				i++
				continue
			}
			inQuote = !inQuote
			if inQuote {
				b.WriteString("'?'")
			}
			continue
		}
		if !inQuote {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (l *gormLogger) write(ctx context.Context, level slog.Level, msg string, data ...any) {
	if len(data) > 0 {
		msg = fmt.Sprintf(msg, data...)
	}
	l.log(ctx, level, msg)
}

func (l *gormLogger) log(ctx context.Context, level slog.Level, msg string, attrs ...slog.Attr) {
	attrs = append(attrs, reqctx.LogAttrs(ctx)...)
	l.logger.LogAttrs(ctx, level, msg, attrs...)
}
