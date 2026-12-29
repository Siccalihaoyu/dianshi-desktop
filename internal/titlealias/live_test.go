package titlealias

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/arixbit/qiuqiu-desktop/internal/catalog"
)

func TestStoreLiveMaoyan(t *testing.T) {
	if os.Getenv("DIANSHI_ALIAS_LIVE") != "1" {
		t.Skip("live Maoyan test: set DIANSHI_ALIAS_LIVE=1")
	}
	s := New()
	if err := s.Load(filepath.Join(t.TempDir(), "title-alias.json")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cases := []struct {
		query string
		in    []catalog.Video
		want  []string
	}{
		{"哈利·波特与魔法石", []catalog.Video{
			{Name: "Harry Potter", Year: "2026"},
			{Name: "Harry Potter and the Philosopher's Stone", Year: "2001"},
		}, []string{"哈利·波特与魔法石", "哈利·波特与魔法石"}},
		{"绝命毒师", []catalog.Video{
			{Name: "Breaking Bad", Year: "2008"},
			{Name: "El Camino: A Breaking Bad Movie", Year: "2019"},
			{Name: "甄嬛传", Year: "2011"},
		}, []string{"绝命毒师", "绝命毒师电影：续命之徒", "甄嬛传"}},
		{"疯狂动物城", []catalog.Video{
			{Name: "Zootopia", Year: "2016"},
			{Name: "Zootopia 2", Year: "2025"},
		}, []string{"疯狂动物城", "疯狂动物城2"}},
	}
	for _, c := range cases {
		s.Ensure(ctx, c.query)
		videos := append([]catalog.Video(nil), c.in...)
		s.Rename(videos, c.query)
		for i, v := range videos {
			if v.Name != c.want[i] {
				t.Errorf("query %q: %q (%s) => %q, want %q", c.query, c.in[i].Name, c.in[i].Year, v.Name, c.want[i])
			}
		}
	}
	// English query guard: the queried title itself keeps its name.
	videos := []catalog.Video{{Name: "Oppenheimer", Year: "2023"}}
	s.Ensure(ctx, "Oppenheimer")
	s.Rename(videos, "Oppenheimer")
	if videos[0].Name != "Oppenheimer" {
		t.Errorf("english query renamed own title to %q", videos[0].Name)
	}
	// Unknown title stays as is.
	videos = []catalog.Video{{Name: "Some Unknown Documentary XYZ", Year: "1999"}}
	s.Rename(videos, "")
	if videos[0].Name != "Some Unknown Documentary XYZ" {
		t.Errorf("unknown title renamed to %q", videos[0].Name)
	}
}