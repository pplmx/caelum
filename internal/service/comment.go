package service

import (
	"context"

	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/biz"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// CommentService implements the CommentService HTTP and gRPC endpoints.
type CommentService struct {
	caelumv1.UnimplementedCommentServiceServer

	commentUseCase *biz.CommentUseCase
}

// NewCommentService creates a CommentService.
func NewCommentService(commentUseCase *biz.CommentUseCase) *CommentService {
	return &CommentService{commentUseCase: commentUseCase}
}

func (s *CommentService) CreateComment(ctx context.Context, req *caelumv1.CreateCommentRequest) (*caelumv1.CreateCommentResponse, error) {
	comment := &biz.Comment{
		PostID:   req.GetPostId(),
		Content:  req.GetContent(),
		Nickname: req.GetNickname(),
		Email:    req.GetEmail(),
		Website:  req.GetWebsite(),
	}
	if req.ParentId != nil {
		parentID := *req.ParentId
		comment.ParentID = &parentID
	}
	if req.Rating != nil {
		comment.Rating = *req.Rating
	}

	created, err := s.commentUseCase.CreateComment(ctx, comment)
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.CreateCommentResponse{Comment: commentToProto(created)}, nil
}

func (s *CommentService) GetCommentThread(ctx context.Context, req *caelumv1.GetCommentThreadRequest) (*caelumv1.GetCommentThreadResponse, error) {
	comments, totalCount, err := s.commentUseCase.GetCommentsByID(
		ctx,
		req.GetId(),
		req.GetPage(),
		req.GetPageSize(),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.GetCommentThreadResponse{
		Comments:   commentsToProto(comments),
		TotalCount: totalCount,
	}, nil
}

func (s *CommentService) ListPostComments(ctx context.Context, req *caelumv1.ListPostCommentsRequest) (*caelumv1.ListPostCommentsResponse, error) {
	comments, totalCount, err := s.commentUseCase.GetPostCommentsByPostID(
		ctx,
		req.GetPostId(),
		req.GetPage(),
		req.GetPageSize(),
	)
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.ListPostCommentsResponse{
		Comments:   commentsToProto(comments),
		TotalCount: totalCount,
	}, nil
}

func (s *CommentService) DeleteComment(ctx context.Context, req *caelumv1.DeleteCommentRequest) (*caelumv1.DeleteCommentResponse, error) {
	if err := s.commentUseCase.DeleteComment(ctx, req.GetId()); err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.DeleteCommentResponse{Success: true}, nil
}

func commentsToProto(comments []*biz.Comment) []*caelumv1.Comment {
	result := make([]*caelumv1.Comment, len(comments))
	for i, comment := range comments {
		result[i] = commentToProto(comment)
	}
	return result
}

func commentToProto(comment *biz.Comment) *caelumv1.Comment {
	// Email is intentionally write-only and never returned in responses.
	return &caelumv1.Comment{
		Id:        comment.ID,
		PostId:    comment.PostID,
		ParentId:  comment.ParentID,
		Content:   comment.Content,
		Rating:    comment.Rating,
		Nickname:  optionalString(comment.Nickname),
		Website:   optionalString(comment.Website),
		CreatedAt: timestamppb.New(comment.CreatedAt),
		UpdatedAt: timestamppb.New(comment.UpdatedAt),
	}
}
