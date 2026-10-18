package main

import (
	"fmt"
)

func wordPiece(vocab map[string]int64, word string) []string {
	var res []string
	curr := word
	isFirst := true

	for len(curr) > 0 {
		found := false
		for i := len(curr); i > 0; i-- {
			prefix := curr[:i]
			lookup := prefix
			if !isFirst {
				lookup = "##" + prefix
			}

			if _, ok := vocab[lookup]; ok {
				res = append(res, lookup)
				curr = curr[i:]
				isFirst = false
				found = true
				break
			}
		}

		if !found {
			res = append(res, "[UNK]")
			break
		}
	}
	return res
}

func main() {
	vocab := map[string]int64{
		"[UNK]": 100,
		"caf":   20,
		"é":     21,
	}
	// café is c, a, f, \xc3\xa9
	word := "café"
	fmt.Printf("Word: %s (bytes: %v)\n", word, []byte(word))
	res := wordPiece(vocab, word)
	fmt.Printf("Result: %v\n", res)

	// If we have "café" and we want to match "caf" then "é"
	// If i=4, prefix is "caf\xc3" (invalid)
	// If i=5, prefix is "café"
	// If "café" is not in vocab, it will try i=4, i=3...
	// i=4: prefix = "caf\xc3". Not in vocab.
	// i=3: prefix = "caf". In vocab!
	// curr becomes curr[3:] which is "\xc3\xa9" (é)
	// Next iteration: len(curr) = 2.
	// i=2: prefix = "\xc3\xa9" (é).
	// If "é" is in vocab, it works? 
	// Wait, if it matches "caf", curr becomes "\xc3\xa9".
	// Then it tries to match "\xc3\xa9". 
	// But what if the vocab has "é" but the slicing is weird?
	// If it slices at i=1, prefix is "\xc3". This is invalid UTF-8.
}
