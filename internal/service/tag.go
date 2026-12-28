package service

import (
	"context"

	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/biz"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TagService implements the TagService HTTP and gRPC endpoints.
type TagService struct {
	caelumv1.UnimplementedTagServiceServer

	tagUseCase *biz.TagUseCase
}

// NewTagService creates a TagService.
func NewTagService(tagUseCase *biz.TagUseCase) *TagService {
	return &TagService{tagUseCase: tagUseCase}
}

func (s *TagService) CreateTag(ctx context.Context, req *caelumv1.CreateTagRequest) (*caelumv1.CreateTagResponse, error) {
	tag, err := s.tagUseCase.CreateTag(ctx, &biz.Tag{Name: req.GetName()})
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.CreateTagResponse{Tag: tagToProto(tag)}, nil
}

func (s *TagService) GetTag(ctx context.Context, req *caelumv1.GetTagRequest) (*caelumv1.GetTagResponse, error) {
	tag, err := s.tagUseCase.GetTagByID(ctx, req.GetId())
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.GetTagResponse{Tag: tagToProto(tag)}, nil
}

func (s *TagService) ListTags(ctx context.Context, req *caelumv1.ListTagsRequest) (*caelumv1.ListTagsResponse, error) {
	tags, totalCount, err := s.tagUseCase.ListTags(ctx, req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, mapError(err)
	}

	respTags := make([]*caelumv1.Tag, len(tags))
	for i, tag := range tags {
		respTags[i] = tagToProto(tag)
	}
	return &caelumv1.ListTagsResponse{
		Tags:       respTags,
		TotalCount: totalCount,
	}, nil
}

func (s *TagService) UpdateTag(ctx context.Context, req *caelumv1.UpdateTagRequest) (*caelumv1.UpdateTagResponse, error) {
	tag, err := s.tagUseCase.UpdateTag(ctx, &biz.Tag{
		ID:   req.GetId(),
		Name: req.GetName(),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.UpdateTagResponse{Tag: tagToProto(tag)}, nil
}

func (s *TagService) DeleteTag(ctx context.Context, req *caelumv1.DeleteTagRequest) (*caelumv1.DeleteTagResponse, error) {
	if err := s.tagUseCase.DeleteTag(ctx, req.GetId()); err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.DeleteTagResponse{Success: true}, nil
}

func tagToProto(tag *biz.Tag) *caelumv1.Tag {
	return &caelumv1.Tag{
		Id:        tag.ID,
		Name:      tag.Name,
		Slug:      tag.Slug,
		CreatedAt: timestamppb.New(tag.CreatedAt),
		UpdatedAt: timestamppb.New(tag.UpdatedAt),
	}
}
