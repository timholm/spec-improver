package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/timholm/spec-improver/internal/analyze"
	"github.com/timholm/spec-improver/internal/api"
	"github.com/timholm/spec-improver/internal/config"
	"github.com/timholm/spec-improver/internal/db"
	"github.com/timholm/spec-improver/internal/reader"
	"github.com/timholm/spec-improver/internal/rewrite"
)

func main() {
	log.SetFlags(log.Ltime | log.Lshortfile)

	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "enrich":
		runEnrich()
	case "serve":
		runServe()
	case "import":
		runImport()
	case "status":
		runStatus()
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `spec-improver — deep spec enrichment for factory products

Usage:
  spec-improver enrich [--name <repo>]    Enrich pending specs (or a specific one)
  spec-improver serve                     Start the HTTP API server
  spec-improver import                    Import candidates from Postgres
  spec-improver status                    Show queue status
`)
}

func runEnrich() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	database, err := db.Open(cfg.SQLitePath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer database.Close()

	deepReader := reader.NewDeepReader(cfg.ArchiveURL, cfg.GitHubToken)
	analyzer := analyze.NewAnalyzer(cfg.ClaudeBinary)
	rewriter := rewrite.NewRewriter(cfg.ClaudeBinary)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// If --name flag is provided, enrich just that spec.
	var targetName string
	for i, arg := range os.Args {
		if arg == "--name" && i+1 < len(os.Args) {
			targetName = os.Args[i+1]
			break
		}
	}

	if targetName != "" {
		item, err := database.GetByName(targetName)
		if err != nil {
			log.Fatalf("get %s: %v", targetName, err)
		}
		if item == nil {
			log.Fatalf("spec %q not found in queue", targetName)
		}
		enrichOne(ctx, database, deepReader, analyzer, rewriter, item)
		return
	}

	// Enrich all pending specs.
	items, err := database.ListPending()
	if err != nil {
		log.Fatalf("list pending: %v", err)
	}

	if len(items) == 0 {
		log.Println("no pending specs in queue")
		return
	}

	log.Printf("enriching %d pending specs", len(items))
	for i := range items {
		select {
		case <-ctx.Done():
			log.Println("interrupted, stopping")
			return
		default:
		}
		enrichOne(ctx, database, deepReader, analyzer, rewriter, &items[i])
	}

	log.Println("enrichment complete")
}

func enrichOne(ctx context.Context, database *db.DB, deepReader *reader.DeepReader, analyzer *analyze.Analyzer, rewriter *rewrite.Rewriter, item *db.QueueItem) {
	spec := item.ToSpec()
	log.Printf("[%s] starting enrichment", spec.Name)

	// Phase 1: Deep reading.
	if err := database.UpdateStatus(spec.Name, "reading"); err != nil {
		log.Printf("[%s] update status: %v", spec.Name, err)
	}

	reading, err := deepReader.Read(ctx, spec)
	if err != nil {
		log.Printf("[%s] deep reading failed: %v", spec.Name, err)
		database.UpdateError(spec.Name, fmt.Sprintf("reading: %v", err))
		return
	}
	log.Printf("[%s] deep reading complete: paper=%v, repos=%d, errors=%d",
		spec.Name, reading.Paper != nil, len(reading.Repos), len(reading.Errors))

	// Phase 2: Analysis.
	if err := database.UpdateStatus(spec.Name, "analyzing"); err != nil {
		log.Printf("[%s] update status: %v", spec.Name, err)
	}

	summary := reading.Summary()
	analysis, err := analyzer.Analyze(ctx, summary)
	if err != nil {
		log.Printf("[%s] analysis failed: %v", spec.Name, err)
		database.UpdateError(spec.Name, fmt.Sprintf("analyzing: %v", err))
		return
	}
	analysis.SpecName = spec.Name
	log.Printf("[%s] analysis complete (%d bytes)", spec.Name, len(analysis.RawOutput))

	// Phase 3: Rewrite.
	if err := database.UpdateStatus(spec.Name, "rewriting"); err != nil {
		log.Printf("[%s] update status: %v", spec.Name, err)
	}

	enriched, err := rewriter.Rewrite(ctx, spec, analysis)
	if err != nil {
		log.Printf("[%s] rewrite failed: %v", spec.Name, err)
		database.UpdateError(spec.Name, fmt.Sprintf("rewriting: %v", err))
		return
	}

	// Phase 4: Store result.
	if err := database.UpdateEnriched(spec.Name, enriched.Markdown); err != nil {
		log.Printf("[%s] store enriched: %v", spec.Name, err)
		database.UpdateError(spec.Name, fmt.Sprintf("storing: %v", err))
		return
	}

	log.Printf("[%s] enrichment complete (%d bytes of spec)", spec.Name, len(enriched.Markdown))
}

func runServe() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	database, err := db.Open(cfg.SQLitePath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer database.Close()

	server := api.NewServer(database, cfg.ListenAddr)
	log.Fatal(server.ListenAndServe())
}

func runImport() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	database, err := db.Open(cfg.SQLitePath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer database.Close()

	count, err := database.ImportFromPostgres(cfg.PostgresURL)
	if err != nil {
		log.Fatalf("import: %v", err)
	}
	log.Printf("imported %d candidates from postgres", count)
}

func runStatus() {
	cfg := config.LoadWithDefaults()

	database, err := db.Open(cfg.SQLitePath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer database.Close()

	items, err := database.ListAll()
	if err != nil {
		log.Fatalf("list: %v", err)
	}

	if len(items) == 0 {
		fmt.Println("queue is empty")
		return
	}

	stats := map[string]int{}
	for _, item := range items {
		stats[item.Status]++
	}

	fmt.Printf("Queue: %d items\n", len(items))
	for status, count := range stats {
		fmt.Printf("  %-12s %d\n", status, count)
	}
	fmt.Println()

	for _, item := range items {
		enrichedLen := len(item.EnrichedMD)
		errStr := ""
		if item.Error != "" {
			errStr = fmt.Sprintf(" error=%q", item.Error)
		}
		fmt.Printf("  %-30s %-10s paper=%-14s repos=%-2d enriched=%d bytes%s\n",
			item.Name, item.Status, item.PaperID, len(item.RepoRefs), enrichedLen, errStr)
	}
}
