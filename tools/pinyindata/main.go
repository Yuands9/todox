package main

import (
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"unicode"

	pinyin "github.com/mozillazg/go-pinyin"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: pinyindata <output.gz>")
	}
	if err := generate(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}

func generate(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	writer, err := gzip.NewWriterLevel(file, gzip.BestCompression)
	if err != nil {
		file.Close()
		return err
	}
	buffer := bufio.NewWriter(writer)
	full := pinyin.NewArgs()
	full.Fallback = func(character rune, _ pinyin.Args) []string {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			return []string{string(unicode.ToLower(character))}
		}
		return nil
	}
	first := full
	first.Style = pinyin.FirstLetter
	for character := rune(128); character <= unicode.MaxRune; character++ {
		_, hasPinyin := pinyin.PinyinDict[int(character)]
		if !hasPinyin && !unicode.IsLetter(character) && !unicode.IsDigit(character) {
			continue
		}
		syllable := strings.Join(pinyin.SinglePinyin(character, full), "")
		initial := strings.Join(pinyin.SinglePinyin(character, first), "")
		lower := string(unicode.ToLower(character))
		if syllable == lower && initial == lower {
			continue
		}
		if _, err = fmt.Fprintf(buffer, "%c%s\t%s\n", character, syllable, initial); err != nil {
			break
		}
	}
	return errors.Join(err, buffer.Flush(), writer.Close(), file.Close())
}
