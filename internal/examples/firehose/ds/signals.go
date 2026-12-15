package ds

// Rate is the signals a rate change carries: rate, the rate chosen, in
// updates a second, which the change sends as its payload. Rate is nil when
// the signals lack it. Every signal of the page is local and never sent.
type Rate struct {
	Rate *int `json:"rate"`
}
