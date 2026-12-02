package replica

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrTooLong      = errors.New("replica is longer than 140 characters")
	ErrBlocked      = errors.New("replica contains forbidden content")
	ErrWrongLang    = errors.New("replica is not in the player's language")
	ErrInvalidChars = errors.New("replica contains invalid characters")
)

var (
	linkPattern  = regexp.MustCompile(`(?i)(https?://|www\.|\.(com|net|org|ua|ru|io)\b|@\w)`)
	spacePattern = regexp.MustCompile(`\s+`)
	quoteTrim    = "\"'«»“”„`*_ "
)

var blockedStems = []string{
	"хуй", "хуя", "хує", "хуї", "пизд", "бля", "єба", "ебат", "ебал", "їба", "сука", "суки", "сучк", "мудак", "мудил",
	"підар", "підор", "пидор", "гандон", "гівн", "лайно", "срак", "дупа", "повія", "шльондр", "курв", "довбойоб",
	"самогуб", "вбий себе", "убий себе", "наркот",
	"fuck", "shit", "bitch", "cunt", "dick", "asshole", "bastard", "whore", "slut", "nigg", "fag", "porn",
	"suicide", "kill yourself", "nazi", "drugs",
}

func Validate(text, lang, petName string) (string, error) {
	if !utf8.ValidString(text) {
		return "", ErrInvalidChars
	}
	text = spacePattern.ReplaceAllString(text, " ")
	text = strings.Trim(text, quoteTrim)
	for _, prefix := range []string{petName + ":", petName + " :"} {
		if petName != "" && strings.HasPrefix(text, prefix) {
			text = strings.Trim(text[len(prefix):], quoteTrim)
		}
	}
	if text == "" {
		return "", ErrEmpty
	}
	for _, r := range text {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) && r != '\u200d' && r != '\ufe0f' {
			return "", ErrInvalidChars
		}
	}
	if utf8.RuneCountInString(text) > MaxRunes {
		return "", ErrTooLong
	}
	if linkPattern.MatchString(text) || strings.ContainsAny(text, "<>{}[]#|\\") {
		return "", ErrBlocked
	}
	if blocked(strings.ToLower(text)) {
		return "", ErrBlocked
	}
	if !inLanguage(strings.ReplaceAll(text, petName, ""), NormalizeLang(lang)) {
		return "", ErrWrongLang
	}
	return text, nil
}

var wordPrefixes = []string{"", "за", "на", "до", "від", "по", "роз", "при", "ви", "з", "у", "пере", "недо"}

func blocked(lower string) bool {
	words := strings.FieldsFunc(lower, func(r rune) bool { return !unicode.IsLetter(r) })
	for _, stem := range blockedStems {
		if strings.Contains(stem, " ") || utf8.RuneCountInString(stem) > 3 {
			if strings.Contains(lower, stem) {
				return true
			}
			continue
		}
		for _, w := range words {
			for _, p := range wordPrefixes {
				if strings.HasPrefix(w, p+stem) {
					return true
				}
			}
		}
	}
	return false
}

func inLanguage(text, lang string) bool {
	var cyrillic, latin int
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Cyrillic, r):
			cyrillic++
		case unicode.Is(unicode.Latin, r):
			latin++
		}
	}
	if lang == LangEN {
		return latin > 0 && cyrillic == 0
	}
	return cyrillic > 0 && latin <= cyrillic/4
}
