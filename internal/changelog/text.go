package changelog

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	headingOrListStart = regexp.MustCompile(`^(#|[-*+]\s|\d+[.)]\s)`)
	quoteOrTableStart  = regexp.MustCompile(`^[>|]`)
)

var forbiddenText = []struct{ fragment, description string }{
	{"```", "a code fence"},
	{"<", `"<"`},
	{"@", `"@"`},
	{"![", `"!["`},
	{"](", `"]("`},
	{"]:", `"]:"`},
	{"://", `"://"`},
}

func validateLineStart(line string) error {
	if headingOrListStart.MatchString(line) {
		return errors.New("the text must be plain, without headings or lists")
	}
	if quoteOrTableStart.MatchString(line) {
		return errors.New("the text must be plain, without quotes or tables")
	}
	return nil
}

func validateText(text string) error {
	for _, forbidden := range forbiddenText {
		if strings.Contains(text, forbidden.fragment) {
			return fmt.Errorf("the text contains %s, which is not allowed in plain text", forbidden.description)
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsControl(r):
			return fmt.Errorf("the text contains a control character U+%04X", r)
		case unicode.Is(unicode.Cf, r):
			return fmt.Errorf("the text contains a format character U+%04X", r)
		}
	}
	if length := utf8.RuneCountInString(text); length > MaxTextLength {
		return fmt.Errorf("the text is %d characters, at most %d are allowed", length, MaxTextLength)
	}
	return nil
}

func validateEntryText(text string) error {
	if text == "" {
		return errors.New("the text is empty")
	}
	if err := validateLineStart(text); err != nil {
		return err
	}
	return validateText(text)
}
