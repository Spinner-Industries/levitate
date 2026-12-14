package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/seed"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	anchorText := flag.String("capture-date", "", "capture date in YYYY-MM-DD format (required)")
	timezone := flag.String("timezone", "", "IANA timezone, for example America/Los_Angeles (required)")
	flag.Parse()
	if *anchorText == "" || *timezone == "" {
		log.Fatal("-capture-date and -timezone are required")
	}
	location, err := time.LoadLocation(*timezone)
	if err != nil {
		log.Fatalf("timezone: %v", err)
	}
	anchor, err := time.ParseInLocation("2006-01-02", *anchorText, location)
	if err != nil {
		log.Fatalf("capture date: %v", err)
	}
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()
	if err := seed.RunStagingScreenshotFixture(context.Background(), pool, anchor, *timezone); err != nil {
		log.Fatal(err)
	}
	log.Printf("seeded Free staging screenshot fixture for %s in %s", *anchorText, *timezone)
}
