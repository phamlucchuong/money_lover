package txcategory_test

import (
	"context"
	"testing"

	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeRepo struct {
	txcategory.Repository
	categories map[uuid.UUID]*txcategory.Category
	inUse      map[uuid.UUID]bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		categories: map[uuid.UUID]*txcategory.Category{},
		inUse:      map[uuid.UUID]bool{},
	}
}

func (f *fakeRepo) Create(_ context.Context, c *txcategory.Category) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	cp := *c
	f.categories[c.ID] = &cp
	return nil
}

func (f *fakeRepo) GetByUserAndID(_ context.Context, userID, categoryID uuid.UUID) (*txcategory.Category, error) {
	c, ok := f.categories[categoryID]
	if !ok || c.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *c
	return &cp, nil
}

func (f *fakeRepo) GetByUserParentAndName(_ context.Context, userID uuid.UUID, parentID *uuid.UUID, name string) (*txcategory.Category, error) {
	for _, c := range f.categories {
		if c.UserID != userID || c.Name != name {
			continue
		}
		if parentID == nil && c.ParentID == nil {
			cp := *c
			return &cp, nil
		}
		if parentID != nil && c.ParentID != nil && *c.ParentID == *parentID {
			cp := *c
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeRepo) CountChildren(_ context.Context, userID, categoryID uuid.UUID) (int64, error) {
	var n int64
	for _, c := range f.categories {
		if c.UserID == userID && c.ParentID != nil && *c.ParentID == categoryID {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) GetAllActiveByUserID(_ context.Context, userID uuid.UUID) ([]*txcategory.Category, error) {
	var out []*txcategory.Category
	for _, c := range f.categories {
		if c.UserID == userID {
			cp := *c
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (f *fakeRepo) Update(_ context.Context, c *txcategory.Category) error {
	existing, ok := f.categories[c.ID]
	if !ok || existing.UserID != c.UserID {
		return gorm.ErrRecordNotFound
	}
	cp := *c
	f.categories[c.ID] = &cp
	return nil
}

func (f *fakeRepo) DeleteByUserID(_ context.Context, userID, categoryID uuid.UUID) error {
	c, ok := f.categories[categoryID]
	if !ok || c.UserID != userID {
		return gorm.ErrRecordNotFound
	}
	delete(f.categories, categoryID)
	return nil
}

func usageChecker(f *fakeRepo) txcategory.TransactionUsageChecker {
	return func(_ context.Context, _ uuid.UUID, categoryID uuid.UUID) (bool, error) {
		return f.inUse[categoryID], nil
	}
}

func TestService_Create_ChildInheritsType(t *testing.T) {
	repo := newFakeRepo()
	svc := txcategory.NewService(repo, usageChecker(repo), nil, nil)
	ctx := context.Background()
	userID := uuid.New()

	root, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Food", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)

	child, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Noodles", Type: txcategory.CategoryTypeExpense, ParentID: &root.ID,
	})
	require.NoError(t, err)
	require.NotNil(t, child.ParentID)
	assert.Equal(t, root.ID, *child.ParentID)
}

func TestService_Create_ChildTypeMismatch(t *testing.T) {
	repo := newFakeRepo()
	svc := txcategory.NewService(repo, usageChecker(repo), nil, nil)
	ctx := context.Background()
	userID := uuid.New()

	root, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Food", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)

	_, err = svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Salary", Type: txcategory.CategoryTypeIncome, ParentID: &root.ID,
	})
	require.ErrorIs(t, err, txcategory.ErrCategoryInvalidParent)
}

func TestService_Create_Duplicate(t *testing.T) {
	repo := newFakeRepo()
	svc := txcategory.NewService(repo, usageChecker(repo), nil, nil)
	ctx := context.Background()
	userID := uuid.New()

	_, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Food", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)
	_, err = svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Food", Type: txcategory.CategoryTypeExpense,
	})
	require.ErrorIs(t, err, txcategory.ErrCategoryAlreadyExists)
}

func TestService_Update_CycleBlocked(t *testing.T) {
	repo := newFakeRepo()
	svc := txcategory.NewService(repo, usageChecker(repo), nil, nil)
	ctx := context.Background()
	userID := uuid.New()

	root, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Root", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)
	child, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Child", Type: txcategory.CategoryTypeExpense, ParentID: &root.ID,
	})
	require.NoError(t, err)

	_, err = svc.Update(ctx, userID, root.ID, txcategory.UpdateCategoryRequest{ParentID: &child.ID})
	require.ErrorIs(t, err, txcategory.ErrCategoryInvalidParent)

	_, err = svc.Update(ctx, userID, root.ID, txcategory.UpdateCategoryRequest{ParentID: &root.ID})
	require.ErrorIs(t, err, txcategory.ErrCategoryInvalidParent)
}

func TestService_Update_TypeChangeBlockedWhenChildren(t *testing.T) {
	repo := newFakeRepo()
	svc := txcategory.NewService(repo, usageChecker(repo), nil, nil)
	ctx := context.Background()
	userID := uuid.New()

	root, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Root", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)
	_, err = svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Child", Type: txcategory.CategoryTypeExpense, ParentID: &root.ID,
	})
	require.NoError(t, err)

	newType := txcategory.CategoryTypeIncome
	_, err = svc.Update(ctx, userID, root.ID, txcategory.UpdateCategoryRequest{Type: &newType})
	require.ErrorIs(t, err, txcategory.ErrCategoryHasChildren)
}

func TestService_Delete_BlockedWhenInUse(t *testing.T) {
	repo := newFakeRepo()
	svc := txcategory.NewService(repo, usageChecker(repo), nil, nil)
	ctx := context.Background()
	userID := uuid.New()

	cat, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Food", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)

	require.NoError(t, svc.Delete(ctx, userID, cat.ID))

	cat2, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Travel", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)
	repo.inUse[cat2.ID] = true
	require.ErrorIs(t, svc.Delete(ctx, userID, cat2.ID), txcategory.ErrCategoryInUse)
}

func TestService_Tree_Nested(t *testing.T) {
	repo := newFakeRepo()
	svc := txcategory.NewService(repo, usageChecker(repo), nil, nil)
	ctx := context.Background()
	userID := uuid.New()

	root, err := svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Food", Type: txcategory.CategoryTypeExpense,
	})
	require.NoError(t, err)
	_, err = svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Noodles", Type: txcategory.CategoryTypeExpense, ParentID: &root.ID,
	})
	require.NoError(t, err)
	_, err = svc.Create(ctx, userID, txcategory.CreateCategoryRequest{
		Name: "Salary", Type: txcategory.CategoryTypeIncome,
	})
	require.NoError(t, err)

	tree, err := svc.GetTreeByUserID(ctx, userID, nil)
	require.NoError(t, err)
	require.Len(t, tree, 2)
	for _, node := range tree {
		if node.Name == "Food" {
			require.Len(t, node.Children, 1)
			assert.Equal(t, "Noodles", node.Children[0].Name)
		}
	}
}
