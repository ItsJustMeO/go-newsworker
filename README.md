# go-newsworker

A high-performance Go port of [newsworker](https://github.com/ivbeg/newsworker) —
an advanced news feed extractor and finder that discovers and extracts structured
news items from websites that do not expose RSS or Atom feeds.

## Credits

This library is a native Go reimplementation of the original Python
**newsworker** library created by **Ivan Begtin** (ivan@begtin.tech).

- Original project: <https://github.com/ivbeg/newsworker>
- Original license: BSD

The core extraction algorithm, date-pattern catalogue, class/ID keyword
heuristics, URL sanitisation logic, and feed-discovery strategy are all derived
from the original Python work. This port replaces lxml/BeautifulSoup with
`golang.org/x/net/html`, qddate with a self-contained regex engine, and adds
goroutine-based concurrency, a per-host circuit breaker, and typed error
handling.

## Packages

| Path | Purpose |
|------|---------|
| `pkg/extractor` | HTML → `[]NewsItem` / `*NewsFeed` extraction |
| `pkg/finder` | RSS/Atom feed URL discovery (3 strategies) |
| `pkg/fetcher` | HTTP client with retry, circuit breaker, language detection |
| `pkg/patterns` | Date-parsing engine (15 patterns, 17 locales) |
| `internal/circuit` | Per-host circuit breaker pool |
| `internal/textutil` | Text cleaning and normalisation helpers |
| `internal/urlutil` | URL resolution and tracking-param sanitisation |
| `internal/domutil` | `golang.org/x/net/html` traversal helpers |
| `internal/errs` | Typed sentinel errors |
| `cmd/newsworker` | CLI (`extract`, `scan`, `parsedate` commands) |

## Quick start

```bash
go get github.com/ItsJustMeO/go-newsworker
```

```go
import (
    "context"
    "github.com/ItsJustMeO/go-newsworker/pkg/fetcher"
    "github.com/ItsJustMeO/go-newsworker/pkg/extractor"
)

f := fetcher.New()
res, err := f.FetchHTML(context.Background(), "https://example.com/news")
if err != nil {
    // handle
}
feed, err := extractor.ExtractFeed(context.Background(), res.Doc, res.URL, res.Language)
```

## CLI

```
newsworker extract  <url>          # print extracted news items as JSON
newsworker scan     <url>          # discover RSS/Atom feed URLs
newsworker parsedate <date-string> # test the date-parsing engine
```

## License

BSD — same as the original Python library.
