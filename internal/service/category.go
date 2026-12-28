package service

import (
	"context"

	caelumv1 "github.com/pplmx/caelum/api/caelum/v1"
	"github.com/pplmx/caelum/internal/biz"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// CategoryService implements the CategoryService HTTP and gRPC endpoints.
type CategoryService struct {
	caelumv1.UnimplementedCategoryServiceServer

	categoryUseCase *biz.CategoryUseCase
}

// NewCategoryService creates a CategoryService.
func NewCategoryService(categoryUseCase *biz.CategoryUseCase) *CategoryService {
	return &CategoryService{categoryUseCase: categoryUseCase}
}

func (s *CategoryService) CreateCategory(ctx context.Context, req *caelumv1.CreateCategoryRequest) (*caelumv1.CreateCategoryResponse, error) {
	category, err := s.categoryUseCase.CreateCategory(ctx, &biz.Category{Name: req.GetName()})
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.CreateCategoryResponse{Category: categoryToProto(category)}, nil
}

func (s *CategoryService) GetCategory(ctx context.Context, req *caelumv1.GetCategoryRequest) (*caelumv1.GetCategoryResponse, error) {
	category, err := s.categoryUseCase.GetCategoryByID(ctx, req.GetId())
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.GetCategoryResponse{Category: categoryToProto(category)}, nil
}

func (s *CategoryService) ListCategories(ctx context.Context, req *caelumv1.ListCategoriesRequest) (*caelumv1.ListCategoriesResponse, error) {
	categories, totalCount, err := s.categoryUseCase.ListCategories(ctx, req.GetPage(), req.GetPageSize())
	if err != nil {
		return nil, mapError(err)
	}

	respCategories := make([]*caelumv1.Category, len(categories))
	for i, category := range categories {
		respCategories[i] = categoryToProto(category)
	}
	return &caelumv1.ListCategoriesResponse{
		Categories: respCategories,
		TotalCount: totalCount,
	}, nil
}

func (s *CategoryService) UpdateCategory(ctx context.Context, req *caelumv1.UpdateCategoryRequest) (*caelumv1.UpdateCategoryResponse, error) {
	category, err := s.categoryUseCase.UpdateCategory(ctx, &biz.Category{
		ID:   req.GetId(),
		Name: req.GetName(),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.UpdateCategoryResponse{Category: categoryToProto(category)}, nil
}

func (s *CategoryService) DeleteCategory(ctx context.Context, req *caelumv1.DeleteCategoryRequest) (*caelumv1.DeleteCategoryResponse, error) {
	if err := s.categoryUseCase.DeleteCategory(ctx, req.GetId()); err != nil {
		return nil, mapError(err)
	}
	return &caelumv1.DeleteCategoryResponse{Success: true}, nil
}

func categoryToProto(category *biz.Category) *caelumv1.Category {
	return &caelumv1.Category{
		Id:        category.ID,
		Name:      category.Name,
		Slug:      category.Slug,
		CreatedAt: timestamppb.New(category.CreatedAt),
		UpdatedAt: timestamppb.New(category.UpdatedAt),
	}
}
