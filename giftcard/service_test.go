package giftcard

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testService() (*Service, *time.Time) {
	now := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	return NewService(func() time.Time { return now }), &now
}

func activeCard(t *testing.T, service *Service, id string, balance int64) {
	t.Helper()
	if _, err := service.Create(id, service.now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Activate(id); err != nil {
		t.Fatal(err)
	}
	if balance > 0 {
		if _, err := service.Recharge(id, "initial-"+id, balance); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLifecycleAndRefund(t *testing.T) {
	service, _ := testService()
	activeCard(t, service, "card-1", 100)

	consume, err := service.Consume("card-1", "order-1", 35)
	if err != nil || consume.BalanceAfter != 65 {
		t.Fatalf("consume = %#v, %v", consume, err)
	}
	retry, err := service.Consume("card-1", "order-1", 35)
	if err != nil || retry != consume {
		t.Fatalf("idempotent consume = %#v, %v", retry, err)
	}
	refund, err := service.Refund("card-1", "refund-1", "order-1")
	if err != nil || refund.BalanceAfter != 100 || refund.Reference != "order-1" {
		t.Fatalf("refund = %#v, %v", refund, err)
	}
	if _, err := service.Refund("card-1", "refund-2", "order-1"); !errors.Is(err, ErrAlreadyRefunded) {
		t.Fatalf("second refund error = %v", err)
	}
}

func TestFreezeAllowsOnlyQueries(t *testing.T) {
	service, _ := testService()
	activeCard(t, service, "card-2", 100)
	if _, err := service.Freeze("card-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Get("card-2"); err != nil {
		t.Fatalf("query frozen card: %v", err)
	}
	if _, err := service.Consume("card-2", "order", 1); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("consume frozen card error = %v", err)
	}
	if _, err := service.Recharge("card-2", "recharge", 1); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("recharge frozen card error = %v", err)
	}
	if _, err := service.Unfreeze("card-2"); err != nil {
		t.Fatal(err)
	}
}

func TestExpirationBoundary(t *testing.T) {
	service, now := testService()
	expiresAt := now.Add(time.Minute)
	if _, err := service.Create("card-3", expiresAt); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Activate("card-3"); err != nil {
		t.Fatal(err)
	}
	*now = expiresAt
	card, err := service.Get("card-3")
	if err != nil || card.Status != StatusExpired {
		t.Fatalf("expired card = %#v, %v", card, err)
	}
	if _, err := service.Recharge("card-3", "late", 10); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("late recharge error = %v", err)
	}
}

func TestConcurrentConsumptionNeverOverdraws(t *testing.T) {
	service, _ := testService()
	activeCard(t, service, "card-4", 100)
	var successes atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := service.Consume("card-4", fmt.Sprintf("order-%02d", i), 10)
			if err == nil {
				successes.Add(1)
			} else if !errors.Is(err, ErrInsufficientFund) {
				t.Errorf("consume error = %v", err)
			}
		}(i)
	}
	wg.Wait()
	card, err := service.Get("card-4")
	if err != nil || successes.Load() != 10 || card.Balance != 0 {
		t.Fatalf("successes=%d balance=%d err=%v", successes.Load(), card.Balance, err)
	}
}

func TestBusinessNumberConflict(t *testing.T) {
	service, _ := testService()
	activeCard(t, service, "card-5", 100)
	if _, err := service.Consume("card-5", "same", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Consume("card-5", "same", 11); !errors.Is(err, ErrBusinessConflict) {
		t.Fatalf("changed retry error = %v", err)
	}
}
