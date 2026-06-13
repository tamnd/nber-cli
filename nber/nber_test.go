package nber_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/nber-cli/nber"
)

func newTestClient(ts *httptest.Server) *nber.Client {
	cfg := nber.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return nber.NewClient(cfg)
}

func TestLatest(t *testing.T) {
	resp := nber.APIResult{
		TotalResults: 2,
		Results: []nber.APIPaper{
			{
				Title:       "Inflation and Wages",
				Authors:     []string{`<a href="/people/john_smith">John Smith</a>`},
				Abstract:    "We study the relationship between inflation and wages.",
				DisplayDate: "June 2024",
				URL:         "/papers/w33100",
				NID:         "12345",
			},
			{
				Title:       "Trade and Growth",
				Authors:     []string{`<a href="/people/jane_doe">Jane Doe</a>`},
				Abstract:    "We examine how trade affects growth.",
				DisplayDate: "May 2024",
				URL:         "/papers/w33050",
				NID:         "12344",
			},
		},
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode: %v", err)
		}
	}))
	defer ts.Close()

	c := newTestClient(ts)
	papers, err := c.Latest(context.Background(), 10)
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if len(papers) != 2 {
		t.Fatalf("got %d papers, want 2", len(papers))
	}
	if papers[0].Title != "Inflation and Wages" {
		t.Errorf("title = %q, want %q", papers[0].Title, "Inflation and Wages")
	}
	if papers[0].Number != "w33100" {
		t.Errorf("number = %q, want %q", papers[0].Number, "w33100")
	}
	if papers[0].Authors != "John Smith" {
		t.Errorf("authors = %q, want %q", papers[0].Authors, "John Smith")
	}
	if papers[0].URL != ts.URL+"/papers/w33100" {
		t.Errorf("url = %q, want contains w33100", papers[0].URL)
	}
}

func TestSearch(t *testing.T) {
	resp := nber.APIResult{
		TotalResults: 1,
		Results: []nber.APIPaper{
			{
				Title:       "Monetary Policy",
				Authors:     []string{`<a href="/people/jane_doe">Jane Doe</a>`},
				Abstract:    "Abstract about monetary policy.",
				DisplayDate: "March 2024",
				URL:         "/papers/w33001",
				NID:         "11111",
			},
		},
	}

	var lastQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.Query().Get("q")
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode: %v", err)
		}
	}))
	defer ts.Close()

	c := newTestClient(ts)
	papers, err := c.Search(context.Background(), "monetary", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(papers) != 1 {
		t.Fatalf("got %d papers, want 1", len(papers))
	}
	if lastQuery != "monetary" {
		t.Errorf("query = %q, want %q", lastQuery, "monetary")
	}
}

func TestPaper(t *testing.T) {
	paperHTML := `<html>
<head>
<meta name="citation_title" content="Did Tariffs Help?" />
<meta name="citation_author" content="John Smith" />
<meta name="citation_author" content="Jane Doe" />
<meta name="citation_publication_date" content="2024/11/04" />
</head>
<body>
<div class="page-header__intro-inner">
<p>We study the impact of tariffs on manufacturing productivity in the 19th century United States using disaggregated data.</p>
</div>
</body>
</html>`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(paperHTML))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	p, err := c.Paper(context.Background(), "w33100")
	if err != nil {
		t.Fatalf("Paper: %v", err)
	}
	if p.Title != "Did Tariffs Help?" {
		t.Errorf("title = %q", p.Title)
	}
	if p.Authors != "John Smith; Jane Doe" {
		t.Errorf("authors = %q", p.Authors)
	}
	if p.Date != "2024-11" {
		t.Errorf("date = %q, want %q", p.Date, "2024-11")
	}
	if p.Number != "w33100" {
		t.Errorf("number = %q, want %q", p.Number, "w33100")
	}
	if p.Abstract == "" {
		t.Error("abstract is empty")
	}
}
