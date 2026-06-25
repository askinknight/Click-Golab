package utils

import (
	"regexp"
	"strings"
)

var nonSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)

func Slugify(value string) string {
	slug := strings.ToLower(strings.TrimSpace(value))
	slug = nonSlugPattern.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "post"
	}

	return slug
}
