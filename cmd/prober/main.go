package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

type prober struct {
	url        string
	client     *http.Client
	demoErrors bool
}

type booking struct {
	ID          int64     `json:"id,omitempty"`
	UserID      int64     `json:"user_id"`
	RoomID      int64     `json:"room_id"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Description string    `json:"description"`
}

func (p *prober) request(method, path string, expected int, data, result any) error {
	var body bytes.Buffer
	if data != nil {
		if err := json.NewEncoder(&body).Encode(data); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, p.url+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	started := time.Now()
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	content, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	log.Printf("%s %s: HTTP %d, %s", method, path, resp.StatusCode, time.Since(started).Round(time.Millisecond))
	if err != nil {
		return err
	}
	if resp.StatusCode != expected {
		return fmt.Errorf("ожидался HTTP %d: %.200s", expected, content)
	}
	if result != nil {
		return json.Unmarshal(content, result)
	}
	return nil
}

func (p *prober) probe() error {
	var cleanup []string
	defer func() {
		for i := len(cleanup) - 1; i >= 0; i-- {
			if err := p.request("DELETE", cleanup[i], 204, nil, nil); err != nil {
				log.Printf("Ошибка очистки %s: %v", cleanup[i], err)
			}
		}
	}()

	var user, room struct{ ID int64 }
	if err := p.request("POST", "/api/users", 201, map[string]any{"name": "prober"}, &user); err != nil {
		return err
	}
	cleanup = append(cleanup, fmt.Sprintf("/api/users/%d", user.ID))
	if err := p.request("POST", "/api/rooms", 201, map[string]any{"name": "prober", "capacity": 1}, &room); err != nil {
		return err
	}
	cleanup = append(cleanup, fmt.Sprintf("/api/rooms/%d", room.ID))
	start := time.Now().UTC().Truncate(time.Second).Add(time.Hour)
	input := booking{UserID: user.ID, RoomID: room.ID, StartTime: start, EndTime: start.Add(15 * time.Minute), Description: "prober"}
	var created, saved booking
	if err := p.request("POST", "/api/bookings", 201, input, &created); err != nil {
		return err
	}
	path := fmt.Sprintf("/api/bookings/%d", created.ID)
	cleanup = append(cleanup, path)
	if err := p.request("GET", path, 200, nil, &saved); err != nil {
		return err
	}
	if saved.ID != created.ID || saved.UserID != created.UserID || saved.RoomID != created.RoomID ||
		!saved.StartTime.Equal(created.StartTime) || !saved.EndTime.Equal(created.EndTime) || saved.Description != created.Description {
		return fmt.Errorf("прочитанное бронирование отличается от созданного")
	}
	if p.demoErrors && rand.Int()%4 == 0 {
		// PostgreSQL не принимает нулевой символ в text. Ошибка записи
		// учитывается приложением как HTTP 500 и booking internal_error.
		input.StartTime = input.EndTime
		input.EndTime = input.StartTime.Add(15 * time.Minute)
		input.Description = "prober\x00demo"
		log.Print("HTTP 500 при записи description")
		if err := p.request("POST", "/api/bookings", 500, input, nil); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	url := flag.String("url", "http://localhost:8080", "адрес приложения")
	interval := flag.Duration("interval", 5*time.Second, "пауза между проверками")
	demoErrors := flag.Bool("demo-errors", false, "вызывать одну ошибку HTTP 500 / internal_error за цикл")
	flag.Parse()
	if *interval <= 0 {
		log.Fatal("interval должен быть больше 0")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	p := prober{url: strings.TrimRight(*url, "/"), client: &http.Client{Timeout: 10 * time.Second}, demoErrors: *demoErrors}
	for {
		if ctx.Err() != nil {
			return
		}
		if err := p.probe(); err != nil {
			log.Printf("Ошибка проверки: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(*interval):
		}
	}
}
