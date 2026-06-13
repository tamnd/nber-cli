package nber

import "strings"

// Paper is the working paper record returned by the list and search APIs.
type Paper struct {
	Number   string `json:"number"`
	Title    string `json:"title"`
	Authors  string `json:"authors"`
	Abstract string `json:"abstract"`
	Date     string `json:"date"`
	URL      string `json:"url"`
	JEL      string `json:"jel"`
}

// APIResult is the raw JSON shape from the listing/search endpoint.
type APIResult struct {
	TotalResults int        `json:"totalResults"`
	Results      []APIPaper `json:"results"`
}

// APIPaper is the individual paper shape from the API.
type APIPaper struct {
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	Abstract    string   `json:"abstract"`
	DisplayDate string   `json:"displaydate"`
	URL         string   `json:"url"`
	NID         string   `json:"nid"`
}

func apiPaperToPaper(baseURL string, ap APIPaper) Paper {
	// Extract the paper number from the URL path (/papers/wNNNNN)
	number := ""
	if ap.URL != "" {
		parts := strings.Split(ap.URL, "/")
		if len(parts) > 0 {
			number = parts[len(parts)-1]
		}
	}

	// Strip HTML from authors
	authors := make([]string, len(ap.Authors))
	for i, a := range ap.Authors {
		authors[i] = stripTags(a)
	}

	abs := ap.Abstract
	if len([]rune(abs)) > 200 {
		rs := []rune(abs)
		abs = string(rs[:199]) + "…"
	}

	paperURL := baseURL + ap.URL

	return Paper{
		Number:   number,
		Title:    ap.Title,
		Authors:  strings.Join(authors, "; "),
		Abstract: abs,
		Date:     ap.DisplayDate,
		URL:      paperURL,
		JEL:      "",
	}
}
