package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	kgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"github.com/jackc/pgx/v5"
	"github.com/pplmx/caelum/internal/biz"
	"github.com/pplmx/caelum/internal/config"
	"github.com/pplmx/caelum/internal/data"
	"github.com/pplmx/caelum/internal/metrics"
	"github.com/pplmx/caelum/internal/server"
	"github.com/pplmx/caelum/internal/service"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const postgresTestDSNEnv = "CAELUM_TEST_POSTGRES_DSN"

var testSchemaSeq atomic.Uint64

type testEnv struct {
	t          *testing.T
	client     *http.Client
	httpServer *httptest.Server
	grpcServer *kgrpc.Server
	db         *gorm.DB
	postUC     *biz.PostUseCase
	categoryUC *biz.CategoryUseCase
	tagUC      *biz.TagUseCase
	commentUC  *biz.CommentUseCase
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWithConfig(t, nil)
}

func newTestEnvWithConfig(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	cfg := newTestConfig(t)
	if mutate != nil {
		mutate(cfg)
	}

	gormDB, cleanup, err := data.NewDBConn(cfg, logger)
	if err != nil {
		t.Fatalf("NewDBConn() error = %v", err)
	}
	t.Cleanup(cleanup)

	postRepo := data.NewPostRepository(gormDB)
	categoryRepo := data.NewCategoryRepository(gormDB)
	tagRepo := data.NewTagRepository(gormDB)
	postUC := biz.NewPostUseCase(postRepo, categoryRepo, tagRepo)
	categoryUC := biz.NewCategoryUseCase(categoryRepo)
	tagUC := biz.NewTagUseCase(tagRepo)
	commentUC := biz.NewCommentUseCase(data.NewCommentRepository(gormDB), postRepo)

	postSvc := service.NewPostService(postUC)
	categorySvc := service.NewCategoryService(categoryUC)
	tagSvc := service.NewTagService(tagUC)
	commentSvc := service.NewCommentService(commentUC)

	metricsRegistry := metrics.New()
	httpSrv := server.NewHTTPServer(
		cfg,
		logger,
		data.NewDBChecker(gormDB),
		metricsRegistry,
		categorySvc,
		commentSvc,
		postSvc,
		tagSvc,
	)
	ts := httptest.NewServer(httpSrv)
	t.Cleanup(ts.Close)
	grpcSrv := server.NewGRPCServer(cfg, logger, metricsRegistry, categorySvc, commentSvc, postSvc, tagSvc)

	return &testEnv{
		t:          t,
		client:     &http.Client{Timeout: 5 * time.Second},
		httpServer: ts,
		grpcServer: grpcSrv,
		db:         gormDB,
		postUC:     postUC,
		categoryUC: categoryUC,
		tagUC:      tagUC,
		commentUC:  commentUC,
	}
}

func newTestConfig(t *testing.T) *config.Config {
	t.Helper()
	if dsn := strings.TrimSpace(os.Getenv(postgresTestDSNEnv)); dsn != "" {
		return newPostgresTestConfig(t, dsn)
	}

	dsnName := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	return &config.Config{
		DB: config.DBConfig{
			Driver:      "sqlite",
			DSN:         fmt.Sprintf("file:%s?mode=memory&cache=shared", dsnName),
			AutoMigrate: true,
		},
		HTTP: config.HTTPConfig{Addr: ":0", Timeout: 5 * time.Second},
		GRPC: config.GRPCConfig{Addr: ":0", Timeout: 5 * time.Second},
	}
}

func newPostgresTestConfig(t *testing.T, adminDSN string) *config.Config {
	t.Helper()
	admin, err := gorm.Open(
		postgres.Open(adminDSN),
		&gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)},
	)
	if err != nil {
		t.Fatalf("open postgres admin connection: %v", err)
	}
	schema := fmt.Sprintf("caelum_test_%d_%d", os.Getpid(), testSchemaSeq.Add(1))
	if err := admin.Exec("CREATE SCHEMA " + pgx.Identifier{schema}.Sanitize()).Error; err != nil {
		t.Fatalf("create postgres test schema: %v", err)
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP SCHEMA IF EXISTS " + pgx.Identifier{schema}.Sanitize() + " CASCADE").Error; err != nil {
			t.Logf("drop postgres test schema %s: %v", schema, err)
		}
		if sqlDB, err := admin.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})

	schemaDSN, err := postgresDSNWithSearchPath(adminDSN, schema)
	if err != nil {
		t.Fatalf("derive postgres test DSN: %v", err)
	}
	return &config.Config{
		DB: config.DBConfig{
			Driver:       "postgres",
			DSN:          schemaDSN,
			AutoMigrate:  true,
			MaxOpenConns: 5,
			MaxIdleConns: 2,
		},
		HTTP: config.HTTPConfig{Addr: ":0", Timeout: 5 * time.Second},
		GRPC: config.GRPCConfig{Addr: ":0", Timeout: 5 * time.Second},
	}
}

func postgresDSNWithSearchPath(dsn, schema string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("%s must be a postgres URL", postgresTestDSNEnv)
	}
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func (e *testEnv) createCategory(name string) *biz.Category {
	e.t.Helper()
	category, err := e.categoryUC.CreateCategory(e.t.Context(), &biz.Category{Name: name})
	if err != nil {
		e.t.Fatalf("create category %q: %v", name, err)
	}
	return category
}

func (e *testEnv) createTag(name string) *biz.Tag {
	e.t.Helper()
	tag, err := e.tagUC.CreateTag(e.t.Context(), &biz.Tag{Name: name})
	if err != nil {
		e.t.Fatalf("create tag %q: %v", name, err)
	}
	return tag
}

func (e *testEnv) request(method, path string, body any) (int, map[string]any) {
	e.t.Helper()

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(e.t.Context(), method, e.httpServer.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read response: %v", err)
	}
	var decoded map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			e.t.Fatalf("decode response %q: %v", raw, err)
		}
	}
	return resp.StatusCode, decoded
}

func objectField(t *testing.T, body map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := body[key].(map[string]any)
	if !ok {
		t.Fatalf("field %q is not an object in %v", key, body)
	}
	return value
}

func fieldID(t *testing.T, object map[string]any) uint32 {
	t.Helper()
	value, ok := object["id"].(float64)
	if !ok || value <= 0 {
		t.Fatalf("unexpected id in object: %v", object)
	}
	return uint32(value)
}

func listField(t *testing.T, body map[string]any, key string) []any {
	t.Helper()
	value, ok := body[key].([]any)
	if !ok {
		t.Fatalf("field %q is not a list in %v", key, body)
	}
	return value
}
