package giftcard

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidArgument  = errors.New("invalid argument")
	ErrCardExists       = errors.New("card already exists")
	ErrCardNotFound     = errors.New("card not found")
	ErrInvalidState     = errors.New("operation is not allowed in current state")
	ErrInsufficientFund = errors.New("insufficient balance")
	ErrBusinessConflict = errors.New("business number conflicts with an existing transaction")
	ErrConsumeNotFound  = errors.New("consume transaction not found")
	ErrAlreadyRefunded  = errors.New("consume transaction already refunded")
)

type Status string

const (
	StatusCreated Status = "created"
	StatusActive  Status = "active"
	StatusFrozen  Status = "frozen"
	StatusExpired Status = "expired"
)

type TransactionType string

const (
	TransactionRecharge TransactionType = "recharge"
	TransactionConsume  TransactionType = "consume"
	TransactionRefund   TransactionType = "refund"
)

type Transaction struct {
	BusinessNo   string          `json:"business_no"`
	Type         TransactionType `json:"type"`
	Amount       int64           `json:"amount"`
	Reference    string          `json:"reference,omitempty"`
	BalanceAfter int64           `json:"balance_after"`
	CreatedAt    time.Time       `json:"created_at"`
}

type Card struct {
	ID           string        `json:"id"`
	Status       Status        `json:"status"`
	Balance      int64         `json:"balance"`
	ExpiresAt    time.Time     `json:"expires_at"`
	Transactions []Transaction `json:"transactions,omitempty"`
}

type cardState struct {
	card       Card
	operations map[string]Transaction
	refunded   map[string]bool
}

type Clock func() time.Time

type Service struct {
	mu    sync.RWMutex
	now   Clock
	cards map[string]*cardState
}

func NewService(clock Clock) *Service {
	if clock == nil {
		clock = time.Now
	}
	return &Service{now: clock, cards: make(map[string]*cardState)}
}

func (s *Service) Create(id string, expiresAt time.Time) (Card, error) {
	id = strings.TrimSpace(id)
	if id == "" || !expiresAt.After(s.now()) {
		return Card{}, ErrInvalidArgument
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.cards[id]; exists {
		return Card{}, ErrCardExists
	}
	state := &cardState{
		card:       Card{ID: id, Status: StatusCreated, ExpiresAt: expiresAt.UTC()},
		operations: make(map[string]Transaction),
		refunded:   make(map[string]bool),
	}
	s.cards[id] = state
	return copyCard(state.card), nil
}

func (s *Service) Activate(id string) (Card, error) {
	return s.changeState(id, StatusCreated, StatusActive)
}

func (s *Service) Freeze(id string) (Card, error) {
	return s.changeState(id, StatusActive, StatusFrozen)
}

func (s *Service) Unfreeze(id string) (Card, error) {
	return s.changeState(id, StatusFrozen, StatusActive)
}

func (s *Service) changeState(id string, from, to Status) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.cardLocked(id)
	if err != nil {
		return Card{}, err
	}
	if state.card.Status != from {
		return Card{}, ErrInvalidState
	}
	state.card.Status = to
	return copyCard(state.card), nil
}

func (s *Service) Recharge(id, businessNo string, amount int64) (Transaction, error) {
	return s.applyAmount(id, businessNo, TransactionRecharge, amount, "")
}

func (s *Service) Consume(id, businessNo string, amount int64) (Transaction, error) {
	return s.applyAmount(id, businessNo, TransactionConsume, amount, "")
}

func (s *Service) applyAmount(id, businessNo string, kind TransactionType, amount int64, reference string) (Transaction, error) {
	businessNo = strings.TrimSpace(businessNo)
	if businessNo == "" || amount <= 0 {
		return Transaction{}, ErrInvalidArgument
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.cardLocked(id)
	if err != nil {
		return Transaction{}, err
	}
	if previous, exists := state.operations[businessNo]; exists {
		if previous.Type == kind && previous.Amount == amount && previous.Reference == reference {
			return previous, nil
		}
		return Transaction{}, ErrBusinessConflict
	}
	if state.card.Status != StatusActive {
		return Transaction{}, ErrInvalidState
	}
	if kind == TransactionConsume && state.card.Balance < amount {
		return Transaction{}, ErrInsufficientFund
	}
	if kind == TransactionRecharge {
		state.card.Balance += amount
	} else {
		state.card.Balance -= amount
	}
	tx := Transaction{BusinessNo: businessNo, Type: kind, Amount: amount, Reference: reference, BalanceAfter: state.card.Balance, CreatedAt: s.now().UTC()}
	state.operations[businessNo] = tx
	state.card.Transactions = append(state.card.Transactions, tx)
	return tx, nil
}

func (s *Service) Refund(id, businessNo, consumeBusinessNo string) (Transaction, error) {
	businessNo = strings.TrimSpace(businessNo)
	consumeBusinessNo = strings.TrimSpace(consumeBusinessNo)
	if businessNo == "" || consumeBusinessNo == "" || businessNo == consumeBusinessNo {
		return Transaction{}, ErrInvalidArgument
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.cardLocked(id)
	if err != nil {
		return Transaction{}, err
	}
	if previous, exists := state.operations[businessNo]; exists {
		if previous.Type == TransactionRefund && previous.Reference == consumeBusinessNo {
			return previous, nil
		}
		return Transaction{}, ErrBusinessConflict
	}
	if state.card.Status != StatusActive {
		return Transaction{}, ErrInvalidState
	}
	consume, exists := state.operations[consumeBusinessNo]
	if !exists || consume.Type != TransactionConsume {
		return Transaction{}, ErrConsumeNotFound
	}
	if state.refunded[consumeBusinessNo] {
		return Transaction{}, ErrAlreadyRefunded
	}
	state.card.Balance += consume.Amount
	tx := Transaction{BusinessNo: businessNo, Type: TransactionRefund, Amount: consume.Amount, Reference: consumeBusinessNo, BalanceAfter: state.card.Balance, CreatedAt: s.now().UTC()}
	state.operations[businessNo] = tx
	state.refunded[consumeBusinessNo] = true
	state.card.Transactions = append(state.card.Transactions, tx)
	return tx, nil
}

func (s *Service) Get(id string) (Card, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.cardLocked(id)
	if err != nil {
		return Card{}, err
	}
	return copyCard(state.card), nil
}

func (s *Service) List() []Card {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]Card, 0, len(s.cards))
	for _, state := range s.cards {
		s.expireLocked(state)
		result = append(result, copyCard(state.card))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (s *Service) cardLocked(id string) (*cardState, error) {
	state, exists := s.cards[strings.TrimSpace(id)]
	if !exists {
		return nil, ErrCardNotFound
	}
	s.expireLocked(state)
	return state, nil
}

func (s *Service) expireLocked(state *cardState) {
	if state.card.Status != StatusExpired && !s.now().Before(state.card.ExpiresAt) {
		state.card.Status = StatusExpired
	}
}

func copyCard(card Card) Card {
	card.Transactions = append([]Transaction(nil), card.Transactions...)
	return card
}
