package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"example.com/giftcard/giftcard"
)

type command struct {
	Operation         string    `json:"operation"`
	CardID            string    `json:"card_id"`
	ExpiresAt         time.Time `json:"expires_at"`
	BusinessNo        string    `json:"business_no"`
	ConsumeBusinessNo string    `json:"consume_business_no"`
	Amount            int64     `json:"amount"`
}

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	flag.Parse()
	service := giftcard.NewService(nil)
	if flag.NArg() == 0 || flag.Arg(0) == "serve" {
		log.Printf("礼品卡服务监听 %s", *addr)
		log.Fatal(http.ListenAndServe(*addr, giftcard.NewHTTPHandler(service)))
	}
	if flag.Arg(0) != "cli" {
		log.Fatal("用法: giftcard [serve|cli]")
	}
	if err := runCLI(service); err != nil {
		log.Fatal(err)
	}
}

func runCLI(service *giftcard.Service) error {
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var input command
		if err := json.Unmarshal(scanner.Bytes(), &input); err != nil {
			_ = encoder.Encode(map[string]string{"error": err.Error()})
			continue
		}
		value, err := execute(service, input)
		if err != nil {
			_ = encoder.Encode(map[string]string{"error": err.Error()})
			continue
		}
		if err := encoder.Encode(value); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func execute(service *giftcard.Service, input command) (any, error) {
	switch input.Operation {
	case "create":
		return service.Create(input.CardID, input.ExpiresAt)
	case "activate":
		return service.Activate(input.CardID)
	case "recharge":
		return service.Recharge(input.CardID, input.BusinessNo, input.Amount)
	case "consume":
		return service.Consume(input.CardID, input.BusinessNo, input.Amount)
	case "freeze":
		return service.Freeze(input.CardID)
	case "unfreeze":
		return service.Unfreeze(input.CardID)
	case "refund":
		return service.Refund(input.CardID, input.BusinessNo, input.ConsumeBusinessNo)
	case "get":
		return service.Get(input.CardID)
	case "list":
		return service.List(), nil
	default:
		return nil, fmt.Errorf("未知 operation: %s", input.Operation)
	}
}
