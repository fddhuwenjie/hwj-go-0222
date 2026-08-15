package giftcard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHTTPWorkflow(t *testing.T) {
	service, now := testService()
	server := httptest.NewServer(NewHTTPHandler(service))
	defer server.Close()

	requestJSON(t, http.MethodPost, server.URL+"/cards", map[string]any{"id": "http-1", "expires_at": now.Add(time.Hour)}, http.StatusCreated)
	requestJSON(t, http.MethodPost, server.URL+"/cards/http-1/activate", nil, http.StatusOK)
	requestJSON(t, http.MethodPost, server.URL+"/cards/http-1/recharge", map[string]any{"business_no": "topup-1", "amount": 80}, http.StatusOK)
	requestJSON(t, http.MethodPost, server.URL+"/cards/http-1/consume", map[string]any{"business_no": "order-1", "amount": 25}, http.StatusOK)

	response, err := http.Get(server.URL + "/cards/http-1")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var card Card
	if err := json.NewDecoder(response.Body).Decode(&card); err != nil {
		t.Fatal(err)
	}
	if card.Balance != 55 || len(card.Transactions) != 2 {
		t.Fatalf("card = %#v", card)
	}
}

func TestHTTPRejectsTrailingJSON(t *testing.T) {
	service, now := testService()
	handler := NewHTTPHandler(service)
	body := fmt.Sprintf(`{"id":"http-2","expires_at":%q} {}`, now.Add(time.Hour).Format(time.RFC3339))
	request := httptest.NewRequest(http.MethodPost, "/cards", strings.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if _, err := service.Get("http-2"); !errors.Is(err, ErrCardNotFound) {
		t.Fatalf("trailing JSON request changed state: %v", err)
	}
}

func TestHTTPRefundErrorMapping(t *testing.T) {
	service, now := testService()
	handler := NewHTTPHandler(service)
	expires := now.Add(time.Hour).Format(time.RFC3339)

	doPost := func(path, body string) (int, string) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	// create + activate + recharge + consume
	if code, _ := doPost("/cards", `{"id":"map-1","expires_at":"`+expires+`"}`); code != http.StatusCreated {
		t.Fatalf("create status = %d", code)
	}
	if code, _ := doPost("/cards/map-1/activate", `{}`); code != http.StatusOK {
		t.Fatalf("activate status = %d", code)
	}
	if code, _ := doPost("/cards/map-1/recharge", `{"business_no":"topup-1","amount":50}`); code != http.StatusOK {
		t.Fatalf("recharge status = %d", code)
	}
	if code, _ := doPost("/cards/map-1/consume", `{"business_no":"order-1","amount":30}`); code != http.StatusOK {
		t.Fatalf("consume status = %d", code)
	}

	// refund referencing a non-existent consume is a resource-not-found scenario.
	code, body := doPost("/cards/map-1/refund", `{"business_no":"refund-missing","consume_business_no":"missing-order"}`)
	if code != http.StatusNotFound {
		t.Fatalf("missing consume refund status = %d, want %d; body=%s", code, http.StatusNotFound, body)
	}
	if !strings.Contains(body, `"not_found"`) {
		t.Fatalf("missing consume refund body = %s, want code not_found", body)
	}

	// successful first refund
	if code, _ := doPost("/cards/map-1/refund", `{"business_no":"refund-1","consume_business_no":"order-1"}`); code != http.StatusOK {
		t.Fatalf("first refund status = %d", code)
	}

	// duplicate refund of the same consume remains a business conflict.
	code, body = doPost("/cards/map-1/refund", `{"business_no":"refund-2","consume_business_no":"order-1"}`)
	if code != http.StatusConflict {
		t.Fatalf("duplicate refund status = %d, want %d; body=%s", code, http.StatusConflict, body)
	}
	if !strings.Contains(body, `"conflict"`) {
		t.Fatalf("duplicate refund body = %s, want code conflict", body)
	}

	// insufficient balance remains a 422 error and is not altered.
	code, body = doPost("/cards/map-1/consume", `{"business_no":"order-too-big","amount":100000}`)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("insufficient balance status = %d, want %d; body=%s", code, http.StatusUnprocessableEntity, body)
	}
	if !strings.Contains(body, `"insufficient_balance"`) {
		t.Fatalf("insufficient balance body = %s, want code insufficient_balance", body)
	}

	// reusing a business number with different parameters remains a business conflict.
	code, body = doPost("/cards/map-1/consume", `{"business_no":"order-1","amount":31}`)
	if code != http.StatusConflict {
		t.Fatalf("business conflict status = %d, want %d; body=%s", code, http.StatusConflict, body)
	}
	if !strings.Contains(body, `"conflict"`) {
		t.Fatalf("business conflict body = %s, want code conflict", body)
	}
}

func requestJSON(t *testing.T, method, url string, body any, wantStatus int) {
	t.Helper()
	var encoded bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&encoded).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	request, err := http.NewRequest(method, url, &encoded)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != wantStatus {
		t.Fatalf("status = %d, want %d", response.StatusCode, wantStatus)
	}
}
