package main

import (
	"strings"
	"unicode"

	rw "github.com/mattn/go-runewidth"
	"github.com/rivo/uniseg"
)

// textareaRows is how many rows a bubbles textarea of the given width shows
// value on, so a box can be exactly that tall: a word that no longer fits
// moves to the next row before the line is full, so counting characters is
// too late by up to a word.
func textareaRows(value string, width int) int {
	if width < 1 {
		return 1
	}
	n := 0
	for _, l := range strings.Split(value, "\n") {
		n += len(textareaWrap([]rune(l), width))
	}
	return max(n, 1)
}

// textareaWrap is bubbles' textarea wrap (v1.0.0, MIT), which it doesn't
// export: words move to the next row whole, and a row that ends exactly at the
// width gets a row after it for the cursor.
func textareaWrap(runes []rune, width int) [][]rune {
	var (
		lines  = [][]rune{{}}
		word   = []rune{}
		row    int
		spaces int
	)
	for _, r := range runes {
		if unicode.IsSpace(r) {
			spaces++
		} else {
			word = append(word, r)
		}
		if spaces > 0 {
			if uniseg.StringWidth(string(lines[row]))+uniseg.StringWidth(string(word))+spaces > width {
				row++
				lines = append(lines, []rune{})
			}
			lines[row] = append(lines[row], word...)
			lines[row] = append(lines[row], []rune(strings.Repeat(" ", spaces))...)
			spaces, word = 0, nil
		} else if uniseg.StringWidth(string(word))+rw.RuneWidth(word[len(word)-1]) > width {
			// the word fills a whole row by itself
			if len(lines[row]) > 0 {
				row++
				lines = append(lines, []rune{})
			}
			lines[row] = append(lines[row], word...)
			word = nil
		}
	}
	if uniseg.StringWidth(string(lines[row]))+uniseg.StringWidth(string(word))+spaces >= width {
		lines = append(lines, word)
	} else {
		lines[row] = append(lines[row], word...)
	}
	return lines
}
