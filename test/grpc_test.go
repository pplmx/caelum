package test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/channelz/grpc_channelz_v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

func TestGRPCCreatePostValidation(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	category := env.createCategory("gRPC")
	tag := env.createTag("Proto")

	ctx := t.Context()
	conn := env.startGRPC()

	client := caelumv1.NewPostServiceClient(conn)
	rpcCtx, rpcCancel := context.WithTimeout(ctx, 5*time.Second)
	defer rpcCancel()

	invalidStatus := caelumv1.PostStatus_POST_STATUS_UNSPECIFIED
	_, err := client.CreatePost(rpcCtx, &caelumv1.CreatePostRequest{
		Title:   "Invalid",
		Content: "body",
		Status:  &invalidStatus,
	}, grpc.WaitForReady(true))
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("CreatePost invalid status code = %v, want InvalidArgument (err=%v)", status.Code(err), err)
	}

	categoryID := category.ID
	tagID := tag.ID
	resp, err := client.CreatePost(rpcCtx, &caelumv1.CreatePostRequest{
		Title:      "gRPC Post",
		Content:    "body",
		CategoryId: &categoryID,
		TagIds:     []uint32{tagID},
	}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("CreatePost() error = %v", err)
	}
	if resp.GetPost().GetSlug() != "grpc-post" || resp.GetPost().GetStatus() != caelumv1.PostStatus_POST_STATUS_DRAFT {
		t.Fatalf("unexpected gRPC post: %v", resp.GetPost())
	}
	if resp.GetPost().GetCategory().GetId() != categoryID {
		t.Fatalf("gRPC post category = %v, want id %d", resp.GetPost().GetCategory(), categoryID)
	}
	if tags := resp.GetPost().GetTags(); len(tags) != 1 || tags[0].GetId() != tagID {
		t.Fatalf("gRPC post tags = %v, want id %d", tags, tagID)
	}
}

func TestGRPCConflictUsesAlreadyExists(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	conn := env.startGRPC()
	client := caelumv1.NewCategoryServiceClient(conn)

	rpcCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := client.CreateCategory(rpcCtx, &caelumv1.CreateCategoryRequest{Name: "Grpc"}); err != nil {
		t.Fatalf("first CreateCategory() error = %v", err)
	}
	_, err := client.CreateCategory(rpcCtx, &caelumv1.CreateCategoryRequest{Name: "Grpc"})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("duplicate CreateCategory() code = %v, want AlreadyExists (err=%v)", status.Code(err), err)
	}
}

func TestGRPCChannelzIsBlocked(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	conn := env.startGRPC()
	client := grpc_channelz_v1.NewChannelzClient(conn)

	rpcCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := client.GetTopChannels(rpcCtx, &grpc_channelz_v1.GetTopChannelsRequest{})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("channelz code = %v, want PermissionDenied (err=%v)", status.Code(err), err)
	}
}

func TestProtoJSONCodec(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)

	raw, err := json.Marshal(map[string]any{
		"title":   "Proto JSON",
		"content": "body",
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		env.httpServer.URL+"/api/v1/posts",
		bytes.NewReader(raw),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/protojson")
	req.Header.Set("Accept", "application/protojson")

	resp, err := env.client.Do(req)
	if err != nil {
		t.Fatalf("POST /api/v1/posts: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/protojson") {
		t.Fatalf("Content-Type = %q, want application/protojson", resp.Header.Get("Content-Type"))
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read protojson response: %v", err)
	}
	var reply caelumv1.CreatePostResponse
	if err := protojson.Unmarshal(body, &reply); err != nil {
		t.Fatalf("decode protojson response %q: %v", body, err)
	}
	post := reply.GetPost()
	if post.GetTitle() != "Proto JSON" || post.GetSlug() != "proto-json" ||
		post.GetStatus() != caelumv1.PostStatus_POST_STATUS_DRAFT {
		t.Fatalf("unexpected protojson post: %v", post)
	}
}
