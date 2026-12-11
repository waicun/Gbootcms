package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkTagParser_Render(b *testing.B) {
	p := New()
	registerIfProvider(p, &Context{})
	p.Register("site", func(tagName string, params map[string]string, inner string) string {
		return "Gbootcms 企業官網"
	})
	p.Register("company", func(tagName string, params map[string]string, inner string) string {
		return "Gbootcms Tech"
	})
	p.Register("nav", func(tagName string, params map[string]string, inner string) string {
		return "<li>首頁</li><li>產品</li><li>新聞</li><li>關於</li>"
	})
	p.Register("list", func(tagName string, params map[string]string, inner string) string {
		return "<article><h2>文章標題</h2><p>摘要內容</p></article>"
	})

	tpl := `<!DOCTYPE html>
<html>
<head><title>{pboot:sitetitle}</title></head>
<body>
<header><ul>{pboot:nav num=10 parent=0}<li>[nav:name]</li>{/pboot:nav}</ul></header>
<main>
{pboot:if(1 == 1)}<section>{pboot:list scode=2 num=6}<article>[list:title]</article>{/pboot:list}</section>{else}<p>empty</p>{/pboot:if}
<div>{pboot:companyname}</div>
{pboot:pre}<code>{pboot:sitetitle}</code>{/pboot:pre}
</main>
</body>
</html>`

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := p.Render(tpl)
		if !strings.Contains(out, "Gbootcms") {
			b.Fatalf("unexpected render output")
		}
	}
}

func BenchmarkTemplateStore_Render(b *testing.B) {
	dir := b.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "common"), 0755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "common", "head.html"), []byte("<head><title>{gboot:sitetitle}</title></head>"), 0644); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>{include file='common/head.html'}<body><h1>{gboot:sitetitle}</h1></body></html>"), 0644); err != nil {
		b.Fatal(err)
	}

	tp := New()
	store, err := NewTemplateStore(dir, tp)
	if err != nil {
		b.Fatalf("NewTemplateStore failed: %v", err)
	}
	b.Cleanup(store.Close)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := store.Render("index.html")
		if !strings.Contains(out, "<head>") {
			b.Fatalf("include resolution failed: %s", out)
		}
	}
}
