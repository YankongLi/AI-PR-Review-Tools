package review

import (
	"context"
	"errors"
)

var ErrReviewNotFound = errors.New("review not found")

type Store interface {
	Create(ctx context.Context, item *Review) (*Review, error)
	List(ctx context.Context) ([]Review, error)
	Get(ctx context.Context, id string) (*Review, error)
	Update(ctx context.Context, item *Review) (*Review, error)
}
