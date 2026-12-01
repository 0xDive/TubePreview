package youtube

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestInFlightRefusalCannotShortenCDNCooldown(t *testing.T) {
	client := NewClient()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	requests := make(chan chan string, 2)
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		answer := make(chan string, 1)
		requests <- answer
		select {
		case delay := <-answer:
			header := http.Header{}
			header.Set("Retry-After", delay)
			return &http.Response{StatusCode: 429, Header: header, Body: io.NopCloser(strings.NewReader(""))}, nil
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	})
	done := make(chan int, 2)
	for _, host := range []string{"i.ytimg.com", "i1.ytimg.com"} {
		go func() {
			_, status, _ := client.Get(ctx, "https://"+host+"/vi/dQw4w9WgXcQ/maxresdefault.jpg", "")
			done <- status
		}()
	}
	responses := make([]chan string, 0, 2)
	for range 2 {
		select {
		case ch := <-requests:
			responses = append(responses, ch)
		case <-ctx.Done():
			t.Fatal("both requests must be in flight")
		}
	}
	for i, delay := range []string{"900", "60"} {
		responses[i] <- delay
		select {
		case status := <-done:
			if status != 429 {
				t.Fatalf("status %d", status)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if _, _, err := client.Get(ctx, "https://img.youtube.com/vi/dQw4w9WgXcQ/maxresdefault.jpg", ""); !errors.Is(err, ErrCooldown) {
		t.Fatalf("sibling host error %v", err)
	}
	if remaining := time.Until(client.blockedUntil["youtube-image-cdn"]); remaining < 14*time.Minute {
		t.Fatalf("longer cooldown overwritten: %v", remaining)
	}
}
