// SPDX-License-Identifier: AGPL-3.0-or-later

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func words(t *testing.T, area string) map[string]string {
	t.Helper()
	b, err := os.ReadFile("../../web/src/locales/en/" + area + ".json")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Every code that the service can answer needs words in the web app.
func TestEveryCodeHasWords(t *testing.T) {
	patterns := map[string][]*regexp.Regexp{
		"errors": {
			regexp.MustCompile(`refuse\([^"\n]*"(\w+)"`),
			regexp.MustCompile(`Problem\{(?:Code: )?"(\w+)"`),
			regexp.MustCompile(`(?:code = |code\(err, |reason = |return local, )"(\w+)"`),
			regexp.MustCompile(`"error": "(\w+)"`),
			regexp.MustCompile(`= errors\.New\("([a-z_]+)"\)`),
			regexp.MustCompile(`Phase(?:Failed|RolledBack), "(\w+)"`),
		},
		"activity": {
			regexp.MustCompile(`\.(?:note|audit)\([^"\n]*"(\w+)"`),
			regexp.MustCompile(`helper\.Phase\w+:\s+"(\w+)"`),
		},
	}
	found := map[string]map[string]bool{"errors": {}, "activity": {}}
	for _, dir := range []string{".", "../helper", "../updates", "../measure", "../video"} {
		files, _ := filepath.Glob(dir + "/*.go")
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f) //nolint:gosec // our own source
			if err != nil {
				t.Fatal(err)
			}
			for area, res := range patterns {
				for _, re := range res {
					for _, m := range re.FindAllStringSubmatch(string(b), -1) {
						found[area][m[1]] = true
					}
				}
			}
		}
	}
	if len(found["errors"]) < 45 || len(found["activity"]) < 10 {
		t.Fatalf("found too few codes: %d errors, %d activities", len(found["errors"]), len(found["activity"]))
	}
	for area, codes := range found {
		have := words(t, area)
		for c := range codes {
			if have[c] == "" {
				t.Errorf("%s has no words for %q", area, c)
			}
		}
		if area == "activity" {
			for c := range have {
				if !codes[c] {
					t.Errorf("activity has unused words %q", c)
				}
			}
		}
	}
}
