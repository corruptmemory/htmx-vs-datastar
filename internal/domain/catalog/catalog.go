// Package catalog is the product catalog behind the active-search and
// infinite-scroll examples: 100,000 made-up products generated from a seed,
// the same list at three sizes, a search over them, pages of each category's
// products and the packed form a browser downloads. A [Catalog] never changes
// once made and is shared by every session. All data is synthetic.
package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"github.com/corruptmemory/htmx-vs-datastar/internal/session"
)

// Sizes lists the catalog sizes, smallest first; each is the start of the
// next.
var Sizes = [3]int{1000, 10000, 100000}

// DefaultSize is the size a page starts with, and the size a request for an
// unknown size gets.
const DefaultSize = 100000

const (
	// Limit is the most products a search returns.
	Limit = 50
	// MaxQuery is the number of code points kept of a query.
	MaxQuery = 100
)

// Field is a searched field of a product.
type Field int

// The searched fields, in the order of a product's search text.
const (
	FieldSKU Field = iota
	FieldName
	FieldBrand
	FieldCategory
)

// Product is one product. Every text field is printable ASCII; Price is in
// cents.
type Product struct {
	SKU, Name, Brand, Category string
	Price, Stock               int
}

// Text returns the text of field f.
func (p Product) Text(f Field) string {
	switch f {
	case FieldSKU:
		return p.SKU
	case FieldName:
		return p.Name
	case FieldBrand:
		return p.Brand
	default:
		return p.Category
	}
}

// Packed is one size's catalog in the packed format, with the first 16 hex
// digits of the SHA-256 of Body. The Body of a Packed from [Catalog.Packed]
// is shared and must not be modified.
type Packed struct {
	Body []byte
	Hash string
}

// The word lists. A name is a noun with an optional adjective, material and
// measure in front or behind; no word holds a digit.
var (
	adjectives = []string{"Compact", "Sturdy", "Folding", "Carpenter's", "Quiet", "Portable", "Classic", "Sleek",
		"Rugged", "Nimble", "Stackable", "Reversible", "Heavy-Duty", "Adjustable", "Lightweight", "Polished"}
	materials = []string{"Steel", "Oak", "Copper", "Canvas", "Ceramic", "Bamboo", "Rubber", "Linen", "Brass",
		"Glass", "Walnut", "Cotton"}
	nouns = []string{"Widget", "Widgeon", "Wire", "Lamp", "Hammer", "Basket", "Shelf", "Kettle", "Mug", "Bench",
		"Clock", "Brush", "Hook", "Ladder", "Planter", "Stool", "Tray", "Vase", "Wrench", "Blanket", "Lantern",
		"Pillow", "Mirror", "Crate", "Funnel", "Bucket", "Rack", "Cushion", "Mallet", "Chisel"}
	measures = []string{"Mini", "Large", "Pro", "Deluxe", "Set", "Kit", "Twin-Pack", "Bulk-Pack", "Travel-Size"}

	brands = []string{"Pogglethatch", "Bramwhistle", "Dabblefin", "Quindleburr", "Tumblewren", "Snorrick", "Fumblepine", "Glimmerjot",
		"Hobblejaw", "Jorbletuft", "Lumpkettle", "Mirthpod", "Nettlecog", "Orbbin", "Pibblefen", "Quomblesnap",
		"Rumbletoe", "Sprocklet", "Thimbletusk", "Umblesnorf", "Vexpot", "Wobblefig", "Yodelbark", "Zorbleknap",
		"Crumpwhisk", "Dorkel", "Eddlepaw", "Fluxnib", "Gabblesprig", "Hizzlebeam", "Kropplethane", "Loddlecrimp",
		"Nibblethorn", "Ozzlebean", "Pumpkelt", "Skrimble", "Trundlebee", "Blorptin", "Fennelcrake",
		"Quoit & Tansy"}

	categories = []string{"Kitchen", "Garden", "Office", "Outdoor", "Lighting", "Tools", "Hardware", "Bath",
		"Bedding", "Storage", "Furniture", "Toys", "Sports", "Pets", "Automotive", "Electronics", "Cleaning",
		"Craft", "Stationery", "Travel"}
)

// Catalog is the product list at all sizes, with each product's search text,
// each size's packed body and each category's products. It never changes
// once made and is safe for concurrent use.
type Catalog struct {
	products   []Product
	text       []string // search text of each product, parallel to products
	packed     [len(Sizes)]Packed
	byCategory map[string][]int // indexes into products of each category's products, in order
}

// New generates the catalog from seed: the same seed gives the same
// catalog. The products, their search text, the three packed bodies and the
// index of each category's products are all built before it returns.
func New(seed uint64) *Catalog {
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	c := &Catalog{
		products: make([]Product, DefaultSize),
		text:     make([]string, DefaultSize),
	}
	sku := 0
	maxRatio := math.Log(250000.0 / 99.0)
	for i := range c.products {
		sku += 1 + r.IntN(9)
		stock := 0
		if r.IntN(100) >= 8 {
			stock = 1 + r.IntN(500)
		}
		p := Product{
			SKU:      fmt.Sprintf("PN-%07d", sku),
			Name:     name(r),
			Brand:    brands[r.IntN(len(brands))],
			Category: categories[r.IntN(len(categories))],
			Price:    min(250000, 99+int(99*math.Expm1(r.Float64()*maxRatio))),
			Stock:    stock,
		}
		c.products[i] = p
		c.text[i] = searchText(p)
	}
	for i, size := range Sizes {
		c.packed[i] = pack(c.products[:size])
	}
	c.byCategory = indexCategories(c.products)
	return c
}

// name draws two to four words: the noun, plus one to three of an
// adjective, a material and a measure, kept in that order.
func name(r *rand.Rand) string {
	parts := make([]string, 0, 4)
	extras := 1 + r.IntN(3)
	use := [3]bool{}
	for n := 0; n < extras; {
		if k := r.IntN(3); !use[k] {
			use[k] = true
			n++
		}
	}
	if use[0] {
		parts = append(parts, adjectives[r.IntN(len(adjectives))])
	}
	if use[1] {
		parts = append(parts, materials[r.IntN(len(materials))])
	}
	parts = append(parts, nouns[r.IntN(len(nouns))])
	if use[2] {
		parts = append(parts, measures[r.IntN(len(measures))])
	}
	return strings.Join(parts, " ")
}

// searchText joins a product's searched fields, folded, with U+001F between
// them.
func searchText(p Product) string {
	return foldASCII(p.SKU + "\x1f" + p.Name + "\x1f" + p.Brand + "\x1f" + p.Category)
}

// pack encodes products in the packed format: one columnar JSON object, with
// brand and category as indexes into their lists.
func pack(products []Product) Packed {
	type body struct {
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
	n := len(products)
	b := body{Size: n, Brands: brands, Categories: categories,
		SKU: make([]string, n), Name: make([]string, n), Brand: make([]int, n),
		Category: make([]int, n), Price: make([]int, n), Stock: make([]int, n)}
	brandIdx, catIdx := index(brands), index(categories)
	for i, p := range products {
		b.SKU[i], b.Name[i] = p.SKU, p.Name
		b.Brand[i], b.Category[i] = brandIdx[p.Brand], catIdx[p.Category]
		b.Price[i], b.Stock[i] = p.Price, p.Stock
	}
	out, err := json.Marshal(b)
	if err != nil {
		panic("catalog: packing: " + err.Error()) // plain slices of strings and ints always encode
	}
	sum := sha256.Sum256(out)
	return Packed{Body: out, Hash: hex.EncodeToString(sum[:])[:16]}
}

func index(words []string) map[string]int {
	m := make(map[string]int, len(words))
	for i, w := range words {
		m[w] = i
	}
	return m
}

// Packed returns the packed catalog of size, and false when size is not one
// of [Sizes]. The returned Body is shared by every caller and must not be
// modified.
func (c *Catalog) Packed(size int) (Packed, bool) {
	for i, s := range Sizes {
		if s == size {
			return c.packed[i], true
		}
	}
	return Packed{}, false
}

// FormatCount writes n, which must not be negative, with commas between
// groups of three digits: 2914 becomes "2,914".
func FormatCount(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	head := len(s) % 3
	if head > 0 {
		b.WriteString(s[:head])
	}
	for i := head; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

// FormatPrice writes cents, which must not be negative, as dollars with
// grouped thousands: 123456 becomes "$1,234.56".
func FormatPrice(cents int) string {
	return fmt.Sprintf("$%s.%02d", FormatCount(cents/100), cents%100)
}

// sizeInfo describes one size in a [Catalog.Snapshot].
type sizeInfo struct {
	Products    int    `json:"products"`
	PackedBytes int    `json:"packedBytes"`
	Hash        string `json:"hash"`
}

// snapshot is the state the lab's panel shows for a catalog.
type snapshot struct {
	Source string     `json:"source"`
	Shared string     `json:"shared"`
	Kept   string     `json:"kept"`
	Sizes  []sizeInfo `json:"sizes"`
}

// Snapshot describes the catalog, the same for every session: it is made
// from the seed, read-only and shared, and nothing is kept per session. It
// lists each size with its product count, packed bytes and hash.
func (c *Catalog) Snapshot(session.ID) any {
	s := snapshot{
		Source: "made from the seed, once, when the server starts",
		Shared: "read-only, shared by every session and every column",
		Kept:   "nothing is kept per session",
	}
	for i, size := range Sizes {
		s.Sizes = append(s.Sizes, sizeInfo{Products: size, PackedBytes: len(c.packed[i].Body), Hash: c.packed[i].Hash})
	}
	return s
}

// Watch returns a channel that never receives, as the catalog never changes,
// and a stop function that does nothing.
func (c *Catalog) Watch(session.ID) (<-chan struct{}, func()) {
	return make(chan struct{}), func() {}
}

// Reset does nothing: there is no per-session state to clear.
func (c *Catalog) Reset(session.ID) {}
