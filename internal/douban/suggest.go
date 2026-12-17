package douban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/arixbit/qiuqiu-desktop/internal/httpx"
)

const suggestURL = "https://movie.douban.com/j/subject_suggest?q="

// Suggestion is one title from Douban's search suggestion endpoint. It is a
// direct lookup with no local cache: the caller asked what the web says now.
type Suggestion struct {
	Title    string `json:"title"`
	SubTitle string `json:"sub_title"`
	Year     string `json:"year"`
	Episode  string `json:"episode"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	URL      string `json:"url"`
	Img      string `json:"img"`
}

// Suggest searches titles by name. Episode numbers arrive in Episode instead of
// Title, and Type is "movie" or "tv" like Douban's own search.
func (c *Client) Suggest(ctx context.Context, title string) ([]Suggestion, error) {
	q := strings.TrimSpace(title)
	if q == "" {
		return nil, errors.New("请输入片名")
	}
	body, err := c.suggestBody(ctx, suggestURL+url.QueryEscape(q))
	if err != nil {
		return nil, err
	}
	var raw []Suggestion
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, errors.New("豆瓣搜索返回无法解析")
	}
	out := make([]Suggestion, 0, len(raw))
	for _, item := range raw {
		item.Title = strings.TrimSpace(item.Title)
		item.SubTitle = strings.TrimSpace(item.SubTitle)
		item.Year = strings.TrimSpace(item.Year)
		item.Img = largePoster(item.Img)
		if item.Title == "" || item.ID == "" || item.Type == "" {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

// largePoster asks for Douban's ~400px poster instead of the thumbnail the
// suggestion list ships with; the filename stays the same.
func largePoster(img string) string {
	img = strings.TrimSpace(img)
	return strings.Replace(img, "/s_ratio_poster/", "/l_ratio_poster/", 1)
}

func (c *Client) suggestBody(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, errors.New("豆瓣搜索请求无效")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Referer", "https://movie.douban.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	client := c.HTTP
	if client == nil {
		client = httpx.NewClient(10 * time.Second)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("豆瓣搜索失败：%w", err)
	}
	defer httpx.DrainAndClose(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("豆瓣搜索 HTTP %d", resp.StatusCode)
	}
	body, exceeded, err := httpx.ReadLimit(resp.Body, resp.ContentLength, 1<<20)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, errors.New("豆瓣搜索返回过大")
	}
	return body, nil
}
