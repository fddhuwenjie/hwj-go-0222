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
