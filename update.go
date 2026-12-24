package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	latestRelease = "https://api.github.com/repos/anhdres/carrete/releases/latest"
	downloadPage  = "https://github.com/anhdres/carrete/releases/latest"
)

// newVersion returns the number of the latest release, or nothing if it is not newer than this program or
// cannot be known, as when there is no connection. The request says nothing about the person or this copy.
func newVersion(url string) string {
	r, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return ""
	}
	r.Header.Set("User-Agent", "Carrete")
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(r)
	if err != nil {
		log.Println("looking for a new version:", err)
		return ""
	}
	defer res.Body.Close()
	var latest struct {
		Tag string `json:"tag_name"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&latest) != nil {
		log.Println("looking for a new version:", res.Status)
		return ""
	}
	if v := strings.TrimPrefix(latest.Tag, "v"); newer(v, version) {
		return v
	}
	return ""
}

// newer compares versions such as 1.10.0 and 1.9.2, part by part. Anything else is never newer.
func newer(a, b string) bool {
	x, y := parts(a), parts(b)
	if x == nil || y == nil {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parts(v string) []int {
	n := make([]int, 3) // 1.1 is 1.1.0
	list := strings.Split(v, ".")
	if len(list) > len(n) {
		return nil
	}
	for i, s := range list {
		p, err := strconv.ParseUint(s, 10, 31)
		if err != nil {
			return nil
		}
		n[i] = int(p)
	}
	return n
}
