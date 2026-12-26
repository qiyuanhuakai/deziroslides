package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var validDOI = regexp.MustCompile(`^10\.[0-9]{4,9}/[^\s\x00-\x1f]{1,500}$`)

func (b *editorServices) ImportBibTeX(source string) ([]O, error) {
	return store.ParseBibTeX(source)
}

// Only called by the explicit "Look up DOI" command. The rest of the
// document is never sent, and a cached record works without a connection.
func (b *editorServices) LookupDOI(raw string) (O, error) {
	doi := store.NormalizeDOI(raw)
	if !validDOI.MatchString(doi) {
		return nil, fmt.Errorf("INVALID_DOI")
	}
	cache := ""
	if dir, e := os.UserCacheDir(); e == nil {
		cache = filepath.Join(dir, "DeziroSlides", "doi", fmt.Sprintf("%x.json", sha256.Sum256([]byte(doi))))
		if data, e := os.ReadFile(cache); e == nil {
			var o O
			if json.Unmarshal(data, &o) == nil && o["doi"] == doi {
				return o, nil
			}
		}
	}
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, "https://api.crossref.org/works/"+url.PathEscape(doi), nil)
	if err != nil {
		return nil, fmt.Errorf("INVALID_DOI")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "DeziroSlides/"+version+" (+https://github.com/qiyuanhuakai/deziroslides)")
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("DOI_OFFLINE")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DOI_LOOKUP_FAILED %d", res.StatusCode)
	}
	var v struct {
		Message struct {
			Title     []string                               `json:"title"`
			Container []string                               `json:"container-title"`
			Authors   []struct{ Given, Family, Name string } `json:"author"`
			Issued    struct {
				Date [][]int `json:"date-parts"`
			} `json:"issued"`
		}
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 5<<20)).Decode(&v); err != nil || len(v.Message.Title) == 0 {
		return nil, fmt.Errorf("DOI_LOOKUP_FAILED")
	}
	m := v.Message
	o := O{"doi": doi, "title": m.Title[0]}
	var authors []string
	for _, a := range m.Authors {
		name := strings.TrimSpace(a.Given + " " + a.Family)
		if name == "" {
			name = a.Name
		}
		if name != "" {
			authors = append(authors, name)
		}
	}
	o["author"] = strings.Join(authors, ", ")
	if len(m.Container) > 0 {
		o["journal"] = m.Container[0]
	}
	if len(m.Issued.Date) > 0 && len(m.Issued.Date[0]) > 0 {
		o["year"] = strconv.Itoa(m.Issued.Date[0][0])
	}
	if cache != "" && os.MkdirAll(filepath.Dir(cache), 0700) == nil {
		data, _ := json.Marshal(o)
		_ = store.AtomicWrite(cache, data)
	}
	return o, nil
}
