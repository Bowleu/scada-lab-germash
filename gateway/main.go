// Шлюз: опрос ПЛК по Modbus TCP, архив и события в PostgreSQL.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func env(name, def string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return def
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		log.Fatalf("Ошибка запуска шлюза: %v", err)
	}
	log.Print("Остановка шлюза")
}

func run(ctx context.Context) error {
	plcURL := env("MODBUS_URL", "tcp://localhost:5020")
	dbURL := env("DATABASE_URL", "postgres://scada:scada@localhost:5432/scada")
	intervalText := env("POLL_INTERVAL", "1s")
	interval, err := time.ParseDuration(intervalText)
	if err != nil || interval <= 0 {
		return fmt.Errorf("POLL_INTERVAL должен задавать положительный интервал, получено %q", intervalText)
	}

	store, err := NewStore(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("подключение к БД: %w", err)
	}
	defer store.Close()
	tags, err := store.LoadTags(ctx)
	if err != nil {
		return fmt.Errorf("загрузка тегов: %w", err)
	}
	plc := NewPLC(plcURL)
	defer plc.reset()

	log.Printf("Шлюз запущен: ПЛК %s, тегов %d, период опроса %s", plcURL, len(tags), interval)
	states := make(map[int]State)
	linkDown := false
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}

		samples, err := readSamples(ctx, plc, tags)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if !linkDown {
				log.Printf("Нет связи с ПЛК: %v", err)
			}
			linkDown = true
			continue
		}
		if linkDown {
			log.Print("Связь с ПЛК установлена")
			linkDown = false
		}

		ts := time.Now()
		if err := store.SaveSamples(ctx, ts, samples); err != nil {
			log.Printf("Ошибка записи измерений: %v", err)
		}
		for _, sample := range samples {
			t := sample.Tag
			if t.Limits == nil {
				continue
			}
			prev, ok := states[t.ID]
			if !ok {
				prev = Normal
			}
			next := Evaluate(prev, sample.Value, *t.Limits)
			if next == prev {
				continue
			}
			states[t.ID] = next
			msg := Message(t.Description, t.Unit, next, sample.Value, *t.Limits)
			log.Printf("СОБЫТИЕ %s: %s", next, msg)
			if err := store.SaveEvent(ctx, ts, t, next, sample.Value, msg); err != nil {
				log.Printf("Ошибка записи события для %s: %v", t.Name, err)
			}
		}
	}
}

func readSamples(ctx context.Context, plc *PLC, tags []*Tag) ([]Sample, error) {
	samples := make([]Sample, 0, len(tags))
	for _, t := range tags {
		if t.RegType == "calc" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		value, err := plc.Read(t)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
		samples = append(samples, Sample{Tag: t, Value: value})
	}
	return samples, nil
}
