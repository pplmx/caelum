package service

import (
	"context"
	"fmt"

	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/biz"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// PostService implements the PostService HTTP and gRPC endpoints.
type PostService struct {
	caelumv1.UnimplementedPostServiceServer

	postUseCase *biz.PostUseCase
}

// NewPostService creates a PostService.
func NewPostService(postUseCase *biz.PostUseCase) *PostService {
	return &PostService{postUseCase: postUseCase}
}

func (s *PostService) CreatePost(ctx context.Context, req *caelumv1.CreatePostRequest) (*caelumv1.CreatePostResponse, error) {
	input := biz.PostInput{
		Title:      req.GetTitle(),
		Content:    req.GetContent(),
		Author:     req.GetAuthor(),
		CategoryID: req.GetCategoryId(),
		TagIDs:     req.GetTagIds(),
	}
	if req.Status != nil {
		status, err := postStatusFromProto(*req.Status)
		if err != nil {
			return nil, mapError(err)
		}
		input.Status = status
	}

	created, err := s.postUseCase.Create(ctx, input)
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.CreatePostResponse{Post: postToProto(created)}, nil
}

func (s *PostService) GetPost(ctx context.Context, req *caelumv1.GetPostRequest) (*caelumv1.GetPostResponse, error) {
	post, err := s.postUseCase.GetByID(ctx, req.GetId())
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.GetPostResponse{Post: postToProto(post)}, nil
}

func (s *PostService) GetPostBySlug(ctx context.Context, req *caelumv1.GetPostBySlugRequest) (*caelumv1.GetPostBySlugResponse, error) {
	post, err := s.postUseCase.GetBySlug(ctx, req.GetSlug())
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.GetPostBySlugResponse{Post: postToProto(post)}, nil
}

func (s *PostService) ListPosts(ctx context.Context, req *caelumv1.ListPostsRequest) (*caelumv1.ListPostsResponse, error) {
	opts := &biz.ListOptions{
		Page:       req.GetPage(),
		PageSize:   req.GetPageSize(),
		Author:     req.GetAuthor(),
		CategoryID: req.GetCategoryId(),
		TagID:      req.GetTagId(),
	}
	if req.Status != nil {
		status, err := postStatusFromProto(*req.Status)
		if err != nil {
			return nil, mapError(err)
		}
		opts.Status = status
	}

	posts, totalCount, err := s.postUseCase.List(ctx, opts)
	if err != nil {
		return nil, mapError(err)
	}

	respPosts := make([]*caelumv1.Post, len(posts))
	for i, post := range posts {
		respPosts[i] = postToProto(post)
	}
	return &caelumv1.ListPostsResponse{
		Posts:      respPosts,
		TotalCount: totalCount,
	}, nil
}

func (s *PostService) UpdatePost(ctx context.Context, req *caelumv1.UpdatePostRequest) (*caelumv1.UpdatePostResponse, error) {
	status, err := postStatusFromProto(req.GetStatus())
	if err != nil {
		return nil, mapError(err)
	}
	input := biz.PostInput{
		Title:      req.GetTitle(),
		Content:    req.GetContent(),
		Author:     req.GetAuthor(),
		Status:     status,
		CategoryID: req.GetCategoryId(),
		TagIDs:     req.GetTagIds(),
	}

	post, err := s.postUseCase.Update(ctx, req.GetId(), input)
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.UpdatePostResponse{Post: postToProto(post)}, nil
}

func (s *PostService) DeletePost(ctx context.Context, req *caelumv1.DeletePostRequest) (*caelumv1.DeletePostResponse, error) {
	if err := s.postUseCase.Delete(ctx, req.GetId()); err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.DeletePostResponse{Success: true}, nil
}

func (s *PostService) DeletePostBySlug(ctx context.Context, req *caelumv1.DeletePostBySlugRequest) (*caelumv1.DeletePostBySlugResponse, error) {
	if err := s.postUseCase.DeleteBySlug(ctx, req.GetSlug()); err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.DeletePostBySlugResponse{Success: true}, nil
}

func postToProto(post *biz.Post) *caelumv1.Post {
	var category *caelumv1.Category
	if post.Category != nil {
		category = categoryToProto(post.Category)
	}
	tags := make([]*caelumv1.Tag, len(post.Tags))
	for i, tag := range post.Tags {
		tags[i] = tagToProto(tag)
	}
	return &caelumv1.Post{
		Id:        post.ID,
		Title:     post.Title,
		Content:   post.Content,
		Slug:      post.Slug,
		Status:    postStatusToProto(post.Status),
		Author:    optionalString(post.Author),
		Category:  category,
		Tags:      tags,
		CreatedAt: timestamppb.New(post.CreatedAt),
		UpdatedAt: timestamppb.New(post.UpdatedAt),
	}
}

func postStatusFromProto(status caelumv1.PostStatus) (biz.PostStatus, error) {
	switch status {
	case caelumv1.PostStatus_POST_STATUS_DRAFT:
		return biz.PostStatusDraft, nil
	case caelumv1.PostStatus_POST_STATUS_PUBLISHED:
		return biz.PostStatusPublished, nil
	case caelumv1.PostStatus_POST_STATUS_ARCHIVED:
		return biz.PostStatusArchived, nil
	default:
		return "", fmt.Errorf("%w: invalid post status", biz.ErrInvalidArgument)
	}
}

func postStatusToProto(status biz.PostStatus) caelumv1.PostStatus {
	switch status {
	case biz.PostStatusDraft:
		return caelumv1.PostStatus_POST_STATUS_DRAFT
	case biz.PostStatusPublished:
		return caelumv1.PostStatus_POST_STATUS_PUBLISHED
	case biz.PostStatusArchived:
		return caelumv1.PostStatus_POST_STATUS_ARCHIVED
	default:
		return caelumv1.PostStatus_POST_STATUS_UNSPECIFIED
	}
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
