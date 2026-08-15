package giftcard

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type HTTPHandler struct {
	service *Service
}

func NewHTTPHandler(service *Service) http.Handler {
	return &HTTPHandler{service: service}
}

func (h *HTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.URL.Path == "/healthz" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		return
	}
	if r.URL.Path == "/cards" {
		h.cards(w, r)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "cards" {
		writeError(w, http.StatusNotFound, "route_not_found", "接口不存在")
		return
	}
	h.card(w, r, parts[1], parts[2:])
}

func (h *HTTPHandler) cards(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, h.service.List())
	case http.MethodPost:
		var input struct {
			ID        string    `json:"id"`
			ExpiresAt time.Time `json:"expires_at"`
		}
		if err := decodeJSON(r, &input); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
		card, err := h.service.Create(input.ID, input.ExpiresAt)
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, card)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "请求方法不支持")
	}
}

func (h *HTTPHandler) card(w http.ResponseWriter, r *http.Request, id string, action []string) {
	if len(action) == 0 && r.Method == http.MethodGet {
		card, err := h.service.Get(id)
		if err != nil {
			h.writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, card)
		return
	}
	if len(action) != 1 || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "route_not_found", "接口不存在")
		return
	}
	var result any
	var err error
	switch action[0] {
	case "activate":
		result, err = h.service.Activate(id)
	case "freeze":
		result, err = h.service.Freeze(id)
	case "unfreeze":
		result, err = h.service.Unfreeze(id)
	case "recharge", "consume":
		var input struct {
			BusinessNo string `json:"business_no"`
			Amount     int64  `json:"amount"`
		}
		if decodeErr := decodeJSON(r, &input); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", decodeErr.Error())
			return
		}
		if action[0] == "recharge" {
			result, err = h.service.Recharge(id, input.BusinessNo, input.Amount)
		} else {
			result, err = h.service.Consume(id, input.BusinessNo, input.Amount)
		}
	case "refund":
		var input struct {
			BusinessNo        string `json:"business_no"`
			ConsumeBusinessNo string `json:"consume_business_no"`
		}
		if decodeErr := decodeJSON(r, &input); decodeErr != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", decodeErr.Error())
			return
		}
		result, err = h.service.Refund(id, input.BusinessNo, input.ConsumeBusinessNo)
	default:
		writeError(w, http.StatusNotFound, "route_not_found", "接口不存在")
		return
	}
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *HTTPHandler) writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusConflict
	code := "conflict"
	switch {
	case errors.Is(err, ErrInvalidArgument):
		status, code = http.StatusBadRequest, "invalid_argument"
	case errors.Is(err, ErrCardNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, ErrConsumeNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, ErrInsufficientFund):
		status, code = http.StatusUnprocessableEntity, "insufficient_balance"
	}
	writeError(w, status, code, err.Error())
}

func decodeJSON(r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求体不是有效 JSON: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}
