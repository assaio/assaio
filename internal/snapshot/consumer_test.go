package snapshot_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// This file stands for an outside program: it knows the published field names and the bytes, and
// must never import anything from this repository.

type consumedLine struct {
	Type       string `json:"type"`
	Key        string `json:"key"`
	Tool       string `json:"tool"`
	Session    string `json:"session"`
	Project    string `json:"project"`
	Repository struct {
		Status string  `json:"status"`
		Ref    *string `json:"ref"`
	} `json:"repository"`
	Tokens   map[string]*int64 `json:"tokens"`
	Activity map[string]*int64 `json:"activity"`
	Cost     struct {
		USD    *float64 `json:"usd"`
		Priced bool     `json:"priced"`
	} `json:"cost"`
	StartClass string            `json:"startClass"`
	Schema     string            `json:"schema"`
	Scope      string            `json:"scope"`
	Layers     map[string]string `json:"layers"`
	Sources    []struct {
		Tool    string   `json:"tool"`
		Tier    *string  `json:"tier"`
		Answers []string `json:"answers"`
		LastRun *struct {
			Skipped int `json:"skipped"`
		} `json:"lastRun"`
	} `json:"sources"`
	Counts consumedCounts `json:"counts"`
}

type consumedCounts struct {
	Usage          int   `json:"usage"`
	Sessions       int   `json:"sessions"`
	Steps          *int  `json:"steps"`
	UnpricedUsage  int   `json:"unpricedUsage"`
	UnpricedTokens int64 `json:"unpricedTokens"`
	UntokenedUsage int   `json:"untokenedUsage"`
	LineBlindUsage int   `json:"lineBlindUsage"`
	Repository     struct {
		Resolved   int `json:"resolved"`
		Unresolved int `json:"unresolved"`
		Ambiguous  int `json:"ambiguous"`
	} `json:"repository"`
}

type consumedTotal struct {
	Input, Output, CacheRead, CacheWrite, Reasoning int64
	Cost                                            float64
}

type consumed struct {
	Manifest consumedLine
	Counted  consumedCounts
	ByTool   map[string]consumedTotal
	ByName   map[string]consumedTotal
	ByRef    map[string]consumedTotal
	ByStart  map[string]int
	Lines    []consumedLine
}

func consume(doc []byte) (*consumed, error) {
	c := &consumed{
		ByTool: map[string]consumedTotal{}, ByName: map[string]consumedTotal{}, ByRef: map[string]consumedTotal{},
		ByStart: map[string]int{},
	}
	dec := json.NewDecoder(bytes.NewReader(doc))
	for {
		var l consumedLine
		err := dec.Decode(&l)
		if errors.Is(err, io.EOF) {
			return c, nil
		}
		if err != nil {
			return nil, err
		}
		c.Lines = append(c.Lines, l)
		switch l.Type {
		case "manifest":
			c.Manifest = l
		case "usage":
			c.add(&l)
		case "session":
			c.Counted.Sessions++
			c.ByStart[l.StartClass]++
		case "step":
			if c.Counted.Steps == nil {
				c.Counted.Steps = new(int)
			}
			*c.Counted.Steps++
		default:
			return nil, errors.New("unknown line type " + l.Type)
		}
	}
}

func (c *consumed) add(l *consumedLine) {
	c.Counted.Usage++
	if !l.Cost.Priced {
		c.Counted.UnpricedUsage++
		for _, name := range []string{"input", "output", "cacheRead", "cacheWrite"} {
			c.Counted.UnpricedTokens += orAbsent(l.Tokens[name])
		}
	}
	if l.untokened() {
		c.Counted.UntokenedUsage++
	}
	if l.Activity["linesAdded"] == nil {
		c.Counted.LineBlindUsage++
	}
	switch l.Repository.Status {
	case "resolved":
		c.Counted.Repository.Resolved++
		addTo(c.ByRef, *l.Repository.Ref, l)
	case "unresolved":
		c.Counted.Repository.Unresolved++
	case "ambiguous":
		c.Counted.Repository.Ambiguous++
	}
	addTo(c.ByTool, l.Tool, l)
	addTo(c.ByName, l.Project, l)
}

func (l *consumedLine) untokened() bool {
	for _, v := range l.Tokens {
		if v != nil {
			return false
		}
	}
	return true
}

func addTo(into map[string]consumedTotal, key string, l *consumedLine) {
	t := into[key]
	t.Input += orAbsent(l.Tokens["input"])
	t.Output += orAbsent(l.Tokens["output"])
	t.CacheRead += orAbsent(l.Tokens["cacheRead"])
	t.CacheWrite += orAbsent(l.Tokens["cacheWrite"])
	t.Reasoning += orAbsent(l.Tokens["reasoning"])
	if l.Cost.USD != nil {
		t.Cost += *l.Cost.USD
	}
	into[key] = t
}

// orAbsent leaves an unmeasured counter out of a sum.
func orAbsent(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
