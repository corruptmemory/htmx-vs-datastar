package catalog

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// shared is the one catalog the tests read; building it once keeps the
// 100,000-product generation to one run per test binary.
var shared = sync.OnceValue(func() *Catalog { return New(7) })

func TestDeterministic(t *testing.T) {
	a, b, other := shared(), New(7), New(8)
	if !reflect.DeepEqual(a.products, b.products) {
		t.Error("New(7) twice gave different products")
	}
	for _, size := range Sizes {
		pa, _ := a.Packed(size)
		pb, _ := b.Packed(size)
		if pa.Hash != pb.Hash || !bytes.Equal(pa.Body, pb.Body) {
			t.Errorf("size %d: packed forms differ between two New(7)", size)
		}
		po, _ := other.Packed(size)
		if po.Hash == pa.Hash {
			t.Errorf("size %d: New(8) packed to the same hash as New(7)", size)
		}
	}
	if reflect.DeepEqual(a.products[:1000], other.products[:1000]) {
		t.Error("New(8) gave the same products as New(7)")
	}
}

func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func TestProducts(t *testing.T) {
	c := shared()
	if len(c.products) != DefaultSize {
		t.Fatalf("%d products, want %d", len(c.products), DefaultSize)
	}
	var amp, apos, stockZero bool
	minPrice, maxPrice := 1<<30, 0
	for i, p := range c.products {
		if i > 0 && p.SKU <= c.products[i-1].SKU {
			t.Fatalf("SKU %q at %d is not after %q", p.SKU, i, c.products[i-1].SKU)
		}
		if len(p.SKU) > 12 {
			t.Fatalf("SKU %q longer than 12", p.SKU)
		}
		for f := FieldSKU; f <= FieldCategory; f++ {
			if !printable(p.Text(f)) || p.Text(f) == "" {
				t.Fatalf("product %d field %d %q is not printable ASCII", i, f, p.Text(f))
			}
		}
		amp = amp || strings.Contains(p.Brand, " & ")
		apos = apos || strings.Contains(p.Name, "'")
		stockZero = stockZero || p.Stock == 0
		minPrice, maxPrice = min(minPrice, p.Price), max(maxPrice, p.Price)
		if p.Stock < 0 || p.Stock > 500 {
			t.Fatalf("stock %d out of range", p.Stock)
		}
	}
	if !amp || !apos || !stockZero {
		t.Errorf("amp=%v apostrophe=%v stock0=%v, want all true", amp, apos, stockZero)
	}
	if minPrice < 99 || maxPrice > 250000 {
		t.Errorf("prices %d..%d outside 99..250000", minPrice, maxPrice)
	}
	brands, cats := map[string]bool{}, map[string]bool{}
	for _, p := range c.products[:1000] {
		brands[p.Brand], cats[p.Category] = true, true
	}
	if len(brands) < 2 || len(cats) < 2 {
		t.Errorf("first 1,000 hold %d brands and %d categories", len(brands), len(cats))
	}
	for _, size := range Sizes {
		wi, wid, widget := c.Search("wi", size).Total, c.Search("wid", size).Total, c.Search("widget", size).Total
		if !(wi > wid && wid > widget && widget > 0) {
			t.Errorf("size %d: wi=%d wid=%d widget=%d, want wi > wid > widget > 0", size, wi, wid, widget)
		}
	}
	if got := c.Search("widget", DefaultSize).Total; got <= Limit {
		t.Errorf("widget has %d matches at %d, want more than %d", got, DefaultSize, Limit)
	}
}

func TestNormalizeQuery(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"trim", "  wid  ", "wid"},
		{"controls removed", "a\x00b\tc", "abc"},
		{"tab inside", "wid\tget", "widget"},
		{"del removed", "a\x7fb", "ab"},
		{"nbsp kept", "\u00a0wid", "\u00a0wid"},
		{"bom kept", "\ufeffwid", "\ufeffwid"},
		{"cut to 100 code points", strings.Repeat("é", 150), strings.Repeat("é", 100)},
		{"cut then trimmed", strings.Repeat("x", 99) + "  y", strings.Repeat("x", 99)},
		{"spaces only", "   ", ""},
		{"empty", "", ""},
		{"case kept", "WiD", "WiD"},
		{"controls and spaces trimmed together", "\t  wid \x01 ", "wid"},
		{"controls removed before the cut", strings.Repeat("x", 99) + "\x01yz", strings.Repeat("x", 99) + "y"},
		{"astral cut by code points", strings.Repeat("\U0001F600", 150), strings.Repeat("\U0001F600", 100)},
		{"astral under the limit", strings.Repeat("\U0001F600", 60), strings.Repeat("\U0001F600", 60)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeQuery(tt.in); got != tt.want {
				t.Errorf("NormalizeQuery(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestHitMarksFirstOccurrence(t *testing.T) {
	c := shared()
	var brand string
	for _, p := range c.products {
		if strings.Contains(p.Brand, " & ") {
			brand = p.Brand
			break
		}
	}
	if brand == "" {
		t.Fatal("no product holds an ampersand brand")
	}
	i := strings.Index(brand, " & ")
	spelled := brand[i-1 : i+4]
	q := testFold(spelled)
	r := c.Search(q, DefaultSize)
	if r.Total == 0 || len(r.Hits) == 0 {
		t.Fatalf("query %q found nothing", q)
	}
	for _, h := range r.Hits {
		if h.Field != FieldBrand {
			t.Fatalf("hit field %d, want brand", h.Field)
		}
		if got := h.Product.Text(h.Field)[h.Start:h.End]; got != spelled {
			t.Fatalf("marked %q, want %q", got, spelled)
		}
	}
}

func TestHitMarkIsInTheFirstField(t *testing.T) {
	// "kettle" is in the name and in the brand of the first product, in the
	// brand alone of the second and in the name alone of the third.
	products := []Product{
		{"PN-0000001", "Steel Kettle Set", "Lumpkettle", "Kitchen", 100, 1},
		{"PN-0000002", "Oak Lamp", "Lumpkettle", "Kitchen", 100, 1},
		{"PN-0000003", "Brass Kettle", "Pogglethatch", "Kitchen", 100, 1},
	}
	text := make([]string, len(products))
	for i, p := range products {
		text[i] = searchText(p)
	}
	r := search(products, text, "Kettle")
	if r.Total != 3 || len(r.Hits) != 3 {
		t.Fatalf("total %d, hits %d, want 3 and 3", r.Total, len(r.Hits))
	}
	want := []struct {
		field      Field
		start, end int
	}{{FieldName, 6, 12}, {FieldBrand, 4, 10}, {FieldName, 6, 12}}
	for i, w := range want {
		h := r.Hits[i]
		if h.Field != w.field || h.Start != w.start || h.End != w.end {
			t.Errorf("hit %d: field %d [%d,%d), want field %d [%d,%d)", i, h.Field, h.Start, h.End, w.field, w.start, w.end)
		}
		if got := testFold(h.Product.Text(h.Field)[h.Start:h.End]); got != "kettle" {
			t.Errorf("hit %d marks %q", i, got)
		}
	}
}

func TestNameWordCount(t *testing.T) {
	for i, p := range shared().products {
		if n := len(strings.Fields(p.Name)); n < 2 || n > 4 {
			t.Fatalf("product %d name %q has %d words, want 2 to 4", i, p.Name, n)
		}
	}
}

func TestPacked(t *testing.T) {
	c := shared()
	hashes := map[string]bool{}
	for _, size := range Sizes {
		p, ok := c.Packed(size)
		if !ok {
			t.Fatalf("Packed(%d) not found", size)
		}
		sum := sha256.Sum256(p.Body)
		if want := hex.EncodeToString(sum[:])[:16]; p.Hash != want {
			t.Errorf("size %d: hash %q, want %q", size, p.Hash, want)
		}
		hashes[p.Hash] = true
		keys := `{"size":` + strconv.Itoa(size) + `,"brands":[`
		if !strings.HasPrefix(string(p.Body), keys) {
			t.Errorf("size %d: body starts %.40q, want it to start %q", size, p.Body, keys)
		}
		order := []string{`"brands":`, `"categories":`, `"sku":`, `"name":`, `"brand":`, `"category":`, `"price":`, `"stock":`}
		at := 0
		for _, k := range order {
			i := bytes.Index(p.Body[at:], []byte(k))
			if i < 0 {
				t.Errorf("size %d: key %s missing or out of order", size, k)
				break
			}
			at += i + len(k)
		}
		var d struct {
			Size       int      `json:"size"`
			Brands     []string `json:"brands"`
			Categories []string `json:"categories"`
			SKU        []string `json:"sku"`
			Name       []string `json:"name"`
			Brand      []int    `json:"brand"`
			Category   []int    `json:"category"`
			Price      []int    `json:"price"`
			Stock      []int    `json:"stock"`
		}
		dec := json.NewDecoder(bytes.NewReader(p.Body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&d); err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		lens := []int{len(d.SKU), len(d.Name), len(d.Brand), len(d.Category), len(d.Price), len(d.Stock)}
		for _, n := range lens {
			if n != size {
				t.Fatalf("size %d: array lengths %v, want all %d", size, lens, size)
			}
		}
		if d.Size != size {
			t.Errorf("size field %d, want %d", d.Size, size)
		}
		for i := 0; i < 1000; i++ {
			got := Product{d.SKU[i], d.Name[i], d.Brands[d.Brand[i]], d.Categories[d.Category[i]], d.Price[i], d.Stock[i]}
			if got != c.products[i] {
				t.Fatalf("size %d product %d: decoded %+v, want %+v", size, i, got, c.products[i])
			}
		}
	}
	if len(hashes) != len(Sizes) {
		t.Errorf("sizes share hashes: %v", hashes)
	}
	if _, ok := c.Packed(7); ok {
		t.Error("Packed(7) found")
	}
}

func TestFormat(t *testing.T) {
	counts := []struct {
		in   int
		want string
	}{{0, "0"}, {999, "999"}, {1000, "1,000"}, {2914, "2,914"}, {100000, "100,000"}}
	for _, tt := range counts {
		if got := FormatCount(tt.in); got != tt.want {
			t.Errorf("FormatCount(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
	prices := []struct {
		in   int
		want string
	}{{99, "$0.99"}, {100000, "$1,000.00"}, {123456, "$1,234.56"}, {250000, "$2,500.00"}, {5, "$0.05"}}
	for _, tt := range prices {
		if got := FormatPrice(tt.in); got != tt.want {
			t.Errorf("FormatPrice(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestObservable(t *testing.T) {
	c := shared()
	a, b := c.Snapshot(session.ID("a")), c.Snapshot(session.ID("b"))
	if !reflect.DeepEqual(a, b) {
		t.Error("snapshots differ between sessions")
	}
	if _, err := json.Marshal(a); err != nil {
		t.Errorf("snapshot not encodable: %v", err)
	}
	ch, stop := c.Watch("a")
	ch2, stop2 := c.Watch("a")
	if ch == ch2 {
		t.Error("Watch returned the same channel twice")
	}
	select {
	case <-ch:
		t.Error("watch channel received")
	default:
	}
	stop()
	stop2()
	c.Reset("a")
	if !reflect.DeepEqual(c.Snapshot("a"), a) {
		t.Error("Reset changed the snapshot")
	}
}

func gzipSize(b *testing.B, body []byte, level int) int {
	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		b.Fatal(err)
	}
	if err := w.Close(); err != nil {
		b.Fatal(err)
	}
	return buf.Len()
}

func BenchmarkNew(b *testing.B) {
	for b.Loop() {
		New(7)
	}
}

// BenchmarkIndexCategories builds the index of each category's products,
// the part of [New] that [Catalog.Page] reads.
func BenchmarkIndexCategories(b *testing.B) {
	products := shared().products
	for b.Loop() {
		indexCategories(products)
	}
}

func BenchmarkSearch(b *testing.B) {
	c := shared()
	for _, q := range []string{"a", "wid", "zzzz"} {
		b.Run(q, func(b *testing.B) {
			for b.Loop() {
				c.Search(q, DefaultSize)
			}
		})
	}
}

func BenchmarkGzipPacked(b *testing.B) {
	c := shared()
	for _, size := range Sizes {
		p, _ := c.Packed(size)
		for _, lv := range []struct {
			name  string
			level int
		}{{"default", gzip.DefaultCompression}, {"best", gzip.BestCompression}} {
			b.Run(FormatCount(size)+"/"+lv.name, func(b *testing.B) {
				var n int
				for b.Loop() {
					n = gzipSize(b, p.Body, lv.level)
				}
				b.ReportMetric(float64(len(p.Body)), "raw-bytes")
				b.ReportMetric(float64(n), "gzip-bytes")
			})
		}
	}
}
