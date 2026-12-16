package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The image is built from what .dockerignore lets in, so every Go file and
// embedded file the Linux build reads must get past it, and a module that
// go.mod replaces with a directory must have its go.mod copied before
// `go mod download`. 0.5.0's image failed on both, once go.mod pointed MyGo
// at third_party/mygo.
func TestDockerBuildContext(t *testing.T) {
	ignore, err := os.ReadFile(".dockerignore")
	if err != nil {
		t.Fatal(err)
	}
	admits := dockerignoreMatcher(string(ignore))

	dockerfile, err := os.ReadFile("Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	run := regexp.MustCompile(`(?m)^RUN .*go mod download`).FindIndex(dockerfile)
	if run == nil {
		t.Fatal("Dockerfile runs no go mod download")
	}
	download := run[0]
	copied := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^COPY ([^\n]*)$`).FindAllStringSubmatchIndex(string(dockerfile), -1) {
		if m[0] > download {
			break
		}
		fields := strings.Fields(string(dockerfile)[m[2]:m[3]])
		for _, f := range fields[:len(fields)-1] {
			copied[f] = true
		}
	}

	out, err := exec.Command("go", "mod", "edit", "-json").Output()
	if err != nil {
		t.Fatal(err)
	}
	var mod struct {
		Replace []struct {
			New struct{ Path, Version string }
		}
	}
	if err := json.Unmarshal(out, &mod); err != nil {
		t.Fatal(err)
	}
	for _, r := range mod.Replace {
		if r.New.Version != "" {
			continue
		}
		gomod := filepath.ToSlash(filepath.Join(r.New.Path, "go.mod"))
		if !admits(gomod) {
			t.Errorf(".dockerignore keeps out %s, which go.mod's replace needs", gomod)
		}
		if !copied[gomod] {
			t.Errorf("Dockerfile copies %s only after go mod download", gomod)
		}
	}

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64", "arm"} {
		cmd := exec.Command("go", "list", "-deps", "-json=Dir,GoFiles,EmbedFiles", ".")
		cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list for linux/%s: %v", arch, err)
		}
		dec := json.NewDecoder(strings.NewReader(string(out)))
		for dec.More() {
			var p struct {
				Dir                 string
				GoFiles, EmbedFiles []string
			}
			if err := dec.Decode(&p); err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(wd, p.Dir)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			for _, f := range append(p.GoFiles, p.EmbedFiles...) {
				name := filepath.ToSlash(filepath.Join(rel, f))
				if !admits(name) {
					t.Errorf("linux/%s builds from %s, which .dockerignore keeps out", arch, name)
				}
			}
		}
	}
}

// dockerignoreMatcher reports whether Docker sends a path in the build
// context: the last pattern that matches the path or one of its parent
// directories decides, and a leading ! lets it in.
func dockerignoreMatcher(ignore string) func(string) bool {
	type rule struct {
		re    *regexp.Regexp
		admit bool
	}
	var rules []rule
	for _, line := range strings.Split(ignore, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		admit := strings.HasPrefix(line, "!")
		line = strings.Trim(strings.TrimPrefix(line, "!"), "/")
		var re strings.Builder
		re.WriteString("^")
		for i := 0; i < len(line); i++ {
			switch {
			case strings.HasPrefix(line[i:], "**/"):
				re.WriteString("(.*/)?")
				i += 2
			case strings.HasPrefix(line[i:], "**"):
				re.WriteString(".*")
				i++
			case line[i] == '*':
				re.WriteString("[^/]*")
			case line[i] == '?':
				re.WriteString("[^/]")
			default:
				re.WriteString(regexp.QuoteMeta(line[i : i+1]))
			}
		}
		re.WriteString("$")
		rules = append(rules, rule{regexp.MustCompile(re.String()), admit})
	}
	return func(name string) bool {
		admitted := true
		for _, r := range rules {
			for p := name; p != "."; p = filepath.ToSlash(filepath.Dir(p)) {
				if r.re.MatchString(p) {
					admitted = r.admit
					break
				}
			}
		}
		return admitted
	}
}
