package main

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
)

type Price struct {
	Input     float64 `json:"input"`
	Output    float64 `json:"output"`
	CacheRead float64 `json:"cache_read,omitempty"`
}

var defaultPrices = map[string]Price{
	"claude-fable-5-2":  {8, 40, 0.20},
	"claude-mythos-5-2": {8, 40, 0.20},
	"claude-fable-5-1":  {10, 50, 0},
	"claude-mythos-5-1": {10, 50, 0},
	"claude-fable-5":    {10, 50, 0},
	"claude-opus-5-5":   {4, 20, 0.20},
	"claude-opus-5":     {5, 25, 0},
	"claude-opus-4-8":   {5, 25, 0},
	"claude-opus-4-7":   {5, 25, 0},
	"claude-opus-4-6":   {5, 25, 0},
	"claude-opus-4-5":   {5, 25, 0},
	"claude-opus-4-1":   {15, 75, 0},
	"claude-opus-4":     {15, 75, 0},
	"claude-sonnet-5-5": {2, 10, 0.10},
	"claude-sonnet-5":   {2, 10, 0},
	"claude-sonnet-4-6": {3, 15, 0},
	"claude-sonnet-4-5": {3, 15, 0},
	"claude-sonnet-4":   {3, 15, 0},
	"claude-haiku-5-5":  {0.10, 0.50, 0},
	"claude-haiku-4-5":  {1, 5, 0},
	"claude-3-5-haiku":  {0.80, 4, 0},
}

var dateSuffix = regexp.MustCompile(`-\d{8}$`)

type Pricing struct {
	prices map[string]Price
}

// LoadPricing returns the default price table merged with an optional JSON override file.
func LoadPricing(overridePath string) (*Pricing, error) {
	p := &Pricing{prices: map[string]Price{}}
	for k, v := range defaultPrices {
		p.prices[k] = v
	}
	if overridePath == "" {
		return p, nil
	}
	data, err := os.ReadFile(overridePath)
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	var extra map[string]Price
	if err := json.Unmarshal(data, &extra); err != nil {
		return nil, err
	}
	for k, v := range extra {
		p.prices[k] = v
	}
	return p, nil
}

// Lookup resolves the price of a model id, trying the exact id, the id without date suffix and the longest known prefix.
func (p *Pricing) Lookup(model string) (Price, bool) {
	m := strings.TrimPrefix(strings.ToLower(model), "anthropic.")
	m = strings.TrimSuffix(m, "[1m]")
	if v, ok := p.prices[m]; ok {
		return v, true
	}
	m = dateSuffix.ReplaceAllString(m, "")
	if v, ok := p.prices[m]; ok {
		return v, true
	}
	best := ""
	for k := range p.prices {
		if strings.HasPrefix(m, k) && len(k) > len(best) {
			best = k
		}
	}
	if best != "" {
		return p.prices[best], true
	}
	return Price{}, false
}

type Rates struct {
	In, Out, CW5, CW1h, CR float64
}

// Rates returns the dollar cost per token of each token kind for a model at list prices.
func (p *Pricing) Rates(model, speed string) Rates {
	pr, ok := p.Lookup(model)
	if !ok {
		return Rates{}
	}
	read := pr.CacheRead
	if read == 0 {
		read = pr.Input * 0.1
	}
	f := 1.0 / 1_000_000
	if speed == "fast" {
		f *= 2
	}
	return Rates{
		In:   pr.Input * f,
		Out:  pr.Output * f,
		CW5:  pr.Input * 1.25 * f,
		CW1h: pr.Input * 2 * f,
		CR:   read * f,
	}
}
