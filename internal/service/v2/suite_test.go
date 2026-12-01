package v2_test

//go:generate go tool mockgen -package mock_service -destination ../../mocks/service/mock_v2_ports.go github.com/beastixq/marketplace/internal/service/v2 Repository,Revocations
import (
	"context"
	"errors"
	"testing"
	"time"

	mock "github.com/beastixq/marketplace/internal/mocks/service"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"go.uber.org/mock/gomock"
)

func useCase(t *testing.T) (*svc.Service, *mock.MockRepository) {
	t.Helper()
	r := mock.NewMockRepository(gomock.NewController(t))
	return svc.New(r, nil, nil, svc.Config{}), r
}

func actor(id int64, role m.UserRole) svc.Actor { return svc.Actor{UserID: id, Role: role} }
func value[T any](v T) *T                       { return &v }
func field[T any](v T) d.Field[T]               { return d.Field[T]{Set: true, Value: v} }

var errPersistence = errors.New("persistence failure")

type fixedClock time.Time

func (c fixedClock) Now() time.Time { return time.Time(c) }

func testTime() time.Time { return time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC) }

type txKey struct{}

// expectTx makes lock/write expectations distinguish the transaction context
// from the request context, and checks that the use case returns its callback error.
func expectTx(r *mock.MockRepository, ctx context.Context) context.Context {
	tx := context.WithValue(ctx, txKey{}, true)
	r.EXPECT().WithinTx(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, fn func(context.Context) error) error {
		return fn(tx)
	})
	return tx
}
