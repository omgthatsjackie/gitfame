//go:build !solution

package arguments

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	flag "github.com/spf13/pflag"

	"gitlab.com/slon/shad-go/gitfame/configs"
)

type Args struct {
	Repository   string
	Revision     string
	OrderBy      string
	Format       string
	Extensions   []string
	Languages    []string
	Exclude      []string
	RestrictTo   []string
	UseCommitter bool
	Parallel     int
}

type LanguageExtension struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Extensions []string `json:"extensions"`
}

func getAllowedValues() (map[string][]string, error) {
	var languageExtensions []LanguageExtension
	if err := json.Unmarshal(configs.Config, &languageExtensions); err != nil {
		return nil, fmt.Errorf("failed to parse language extensions: %v", err)
	}
	var languages []string
	for _, lang := range languageExtensions {
		languages = append(languages, strings.ToLower(lang.Name))
	}
	return map[string][]string{
		"orderBy":   {"lines", "commits", "files"},
		"format":    {"tabular", "csv", "json", "json-lines"},
		"languages": languages,
	}, nil
}

func isGitRepo(path string) bool {
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = path
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run() == nil
}

func isValidCommit(commit, path string) bool {
	cmd := exec.Command("git", "rev-parse", "--quiet", "--verify", fmt.Sprintf("%s^{commit}", commit))
	cmd.Dir = path
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Run() == nil
}

func isValidPattern(pattern string) bool {
	_, err := filepath.Glob(pattern)
	return !errors.Is(err, filepath.ErrBadPattern)
}

func validateArgs(args *Args) error {
	allowedValues, err := getAllowedValues()
	if err != nil {
		return err
	}

	if !slices.Contains(allowedValues["orderBy"], args.OrderBy) {
		return fmt.Errorf("invalid --order-by value, allowed values are: lines, commits, files")
	}
	if !slices.Contains(allowedValues["format"], args.Format) {
		return fmt.Errorf("invalid --format value, allowed values are: tabular, csv, json, json-lines")
	}
	if !isGitRepo(args.Repository) {
		return fmt.Errorf("invalid --repository value, either not a Git repo or not a valid path")
	}
	if !isValidCommit(args.Revision, args.Repository) {
		return fmt.Errorf("invalid --revision value, not a commit")
	}
	for _, lang := range args.Languages {
		if !slices.Contains(allowedValues["languages"], lang) {
			fmt.Fprintf(os.Stderr, "invalid --languages value, language %s is not present", lang)
		}
	}
	for _, pattern := range args.Exclude {
		if !isValidPattern(pattern) {
			return fmt.Errorf("invalid --exclude value, pattern %s is incorrect", pattern)
		}
	}
	for _, pattern := range args.RestrictTo {
		if !isValidPattern(pattern) {
			return fmt.Errorf("invalid --restrict-to value, pattern %s is incorrect", pattern)
		}
	}
	if args.Parallel <= 0 {
		return fmt.Errorf("invalid --parallel value, it must be positive")
	}

	return nil
}

func GetLanguageExtensions(languages []string) ([]string, error) {
	var config []LanguageExtension
	if err := json.Unmarshal(configs.Config, &config); err != nil {
		return nil, fmt.Errorf("failed to parse language extensions: %v", err)
	}

	langMap := make(map[string][]string)
	for _, lang := range config {
		langMap[strings.ToLower(lang.Name)] = lang.Extensions
	}

	var languageExtensions []string
	for _, lang := range languages {
		if exts, ok := langMap[lang]; ok {
			languageExtensions = append(languageExtensions, exts...)
		}
	}

	return languageExtensions, nil
}

func Parse() (*Args, error) {
	flagRepository := flag.StringP("repository", "r", ".", "path to git repository")
	flagRevision := flag.StringP("revision", "R", "HEAD", "revision to analyze")
	flagOrderBy := flag.StringP("order-by", "o", "lines", "field to order by (lines, commits, files)")
	flagUseCommitter := flag.BoolP("use-committer", "c", false, "use committer instead of author")
	flagFormat := flag.StringP("format", "f", "tabular", "output format (tabular, csv, json, json-lines)")
	flagExtensions := flag.StringSliceP("extensions", "e", nil, "comma-separated list of file extensions")
	flagLanguages := flag.StringSliceP("languages", "l", nil, "comma-separated list of languages")
	flagExclude := flag.StringSliceP("exclude", "x", nil, "comma-separated list of exclude patterns")
	flagRestrictTo := flag.StringSliceP("restrict-to", "s", nil, "comma-separated list of restrict patterns")
	flagParallel := flag.IntP("parallel", "p", 8, "number of parallel workers")
	flag.Parse()

	args := &Args{
		Repository:   *flagRepository,
		Revision:     *flagRevision,
		OrderBy:      *flagOrderBy,
		Format:       *flagFormat,
		Extensions:   *flagExtensions,
		Languages:    *flagLanguages,
		Exclude:      *flagExclude,
		RestrictTo:   *flagRestrictTo,
		UseCommitter: *flagUseCommitter,
		Parallel:     *flagParallel,
	}

	if err := validateArgs(args); err != nil {
		return nil, err
	}

	return args, nil
}
