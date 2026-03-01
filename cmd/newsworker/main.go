// Command newsworker provides a CLI for the go-newsworker library.
//
// Usage:
//
//	newsworker extract  <url>             Extract news items from a page (JSON)
//	newsworker scan     <url>             Discover RSS/Atom feed URLs on a page
//	newsworker parsedate <date-string>    Test the date-parsing engine
//
// Global flags:
//
//	-timeout duration   HTTP request timeout (default 30s)
//	-lang string        Language hint passed to the extractor (default "en")
//	-pretty             Pretty-print JSON output
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/ItsJustMeO/go-newsworker/pkg/extractor"
	"github.com/ItsJustMeO/go-newsworker/pkg/fetcher"
	"github.com/ItsJustMeO/go-newsworker/pkg/finder"
	"github.com/ItsJustMeO/go-newsworker/pkg/patterns"
)

func main() {
	// ── Global flags ──────────────────────────────────────────────────────────
	timeout := flag.Duration("timeout", 30*time.Second, "HTTP request timeout")
	lang := flag.String("lang", "en", "language hint for the extractor")
	pretty := flag.Bool("pretty", false, "pretty-print JSON output")
	flag.Usage = usage
	flag.Parse()

	if flag.NArg() < 2 {
		usage()
		os.Exit(1)
	}

	command := flag.Arg(0)
	arg := flag.Arg(1)

	ctx, cancel := context.WithTimeout(context.Background(), *timeout+5*time.Second)
	defer cancel()

	var err error
	switch command {
	case "extract":
		err = cmdExtract(ctx, arg, *lang, *timeout, *pretty)
	case "scan":
		err = cmdScan(ctx, arg, *timeout, *pretty)
	case "parsedate":
		err = cmdParseDate(arg, *pretty)
	default:
		fmt.Fprintf(os.Stderr, "newsworker: unknown command %q\n\n", command)
		usage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "newsworker: %v\n", err)
		os.Exit(1)
	}
}

// ── extract ───────────────────────────────────────────────────────────────────

func cmdExtract(ctx context.Context, rawURL, lang string, timeout time.Duration, pretty bool) error {
	f := fetcher.New(
		fetcher.WithTimeout(timeout),
	)

	result, err := f.FetchHTML(ctx, rawURL)
	if err != nil {
		return fmt.Errorf("fetch: %w", err)
	}

	// Use language detected by the fetcher if no override was given.
	if lang == "en" && result.Language != "" {
		lang = result.Language
	}

	feed, err := extractor.ExtractFeed(ctx, result.Document, result.FinalURL, lang)
	if err != nil {
		return fmt.Errorf("extract: %w", err)
	}

	return printJSON(feed, pretty)
}

// ── scan ──────────────────────────────────────────────────────────────────────

func cmdScan(ctx context.Context, rawURL string, timeout time.Duration, pretty bool) error {
	f := fetcher.New(fetcher.WithTimeout(timeout))

	result, err := f.FetchHTML(ctx, rawURL)
	if err != nil {
		return fmt.Errorf("fetch: %w", err)
	}

	feeds, err := finder.Find(ctx, result.Document, result.FinalURL)
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}

	return printJSON(feeds, pretty)
}

// ── parsedate ─────────────────────────────────────────────────────────────────

// parseDateResult is the JSON shape returned by cmdParseDate.
type parseDateResult struct {
	Input   string `json:"input"`
	Parsed  string `json:"parsed,omitempty"`
	RFC3339 string `json:"rfc3339,omitempty"`
	Error   string `json:"error,omitempty"`
}

func cmdParseDate(input string, pretty bool) error {
	engine := patterns.NewDateEngine()
	t, ok := engine.Match(input)

	var res parseDateResult
	res.Input = input

	if !ok {
		res.Error = "no pattern matched"
	} else {
		res.Parsed = t.Format("2006-01-02 15:04:05")
		res.RFC3339 = t.Format(time.RFC3339)
	}

	return printJSON(res, pretty)
}

// ── helpers ───────────────────────────────────────────────────────────────────

func printJSON(v any, pretty bool) error {
	var (
		b   []byte
		err error
	)
	if pretty {
		b, err = json.MarshalIndent(v, "", "  ")
	} else {
		b, err = json.Marshal(v)
	}
	if err != nil {
		return fmt.Errorf("json: %w", err)
	}
	_, err = fmt.Println(string(b))
	return err
}

func usage() {
	fmt.Fprintf(os.Stderr, `go-newsworker — extract news feeds from any web page

Usage:
  newsworker [flags] <command> <argument>

Commands:
  extract  <url>          Fetch URL and extract news items as JSON
  scan     <url>          Discover RSS/Atom feed URLs on a page
  parsedate <date-string> Test the date-parsing engine

Flags:
`)
	flag.PrintDefaults()
}
