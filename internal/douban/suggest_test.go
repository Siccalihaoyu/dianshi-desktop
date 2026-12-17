package douban

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestSuggestParsesAndUpsizesPosters(t *testing.T) {
	var gotQuery, gotReferer string
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		gotReferer = r.Header.Get("Referer")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `[
			{"title":"幽灵公主","sub_title":"もののけ姫","year":"1997","id":"1297359","type":"movie","img":"https://img1.doubanio.com/view/photo/s_ratio_poster/public/p2561439800.jpg"},
			{"title":"幽灵公主","episode":"第1集","year":"2026","id":"36000000","type":"tv","img":""},
			{"title":"","id":"1","type":"movie"},
			{"title":"无编号","type":"movie"}
		]`)
	})
	items, err := c.Suggest(context.Background(), " 幽灵公主 ")
	if err != nil {
		t.Fatal(err)
	}
	if gotQuery != "幽灵公主" || gotReferer != "https://movie.douban.com/" {
		t.Fatalf("query %q referer %q", gotQuery, gotReferer)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2 (empty title and missing id dropped)", len(items))
	}
	first := items[0]
	if first.Title != "幽灵公主" || first.SubTitle != "もののけ姫" || first.Year != "1997" || first.Type != "movie" {
		t.Fatalf("unexpected item: %+v", first)
	}
	if want := "https://img1.doubanio.com/view/photo/l_ratio_poster/public/p2561439800.jpg"; first.Img != want {
		t.Fatalf("poster = %q, want %q", first.Img, want)
	}
	if items[1].Episode != "第1集" || items[1].Type != "tv" {
		t.Fatalf("episode split lost: %+v", items[1])
	}
}

func TestSuggestReportsUpstreamProblems(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	if _, err := c.Suggest(context.Background(), "示例"); err == nil {
		t.Fatal("429 should surface as an error")
	}
	if _, err := c.Suggest(context.Background(), "   "); err == nil {
		t.Fatal("empty title should be rejected before the request")
	}
}
