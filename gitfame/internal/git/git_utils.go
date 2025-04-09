//go:build !solution

package git

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gitlab.com/slon/shad-go/gitfame/internal/arguments"
)

type AuthorInfo struct {
	Name    string
	Lines   int
	Commits int
	Files   int
}

type AuthorStats struct {
	Lines   int
	Commits map[string]struct{}
	Files   map[string]struct{}
}

type commitInfo struct {
	author    string
	committer string
	lines     int
}

func inExtensions(file string, extensions []string) bool {
	if len(extensions) == 0 {
		return true
	}
	ext := filepath.Ext(file)
	for _, e := range extensions {
		if ext == e {
			return true
		}
	}
	return false
}

func inLanguageExtensions(file string, languageExtensions []string) bool {
	if len(languageExtensions) == 0 {
		return true
	}
	ext := filepath.Ext(file)
	for _, e := range languageExtensions {
		if ext == e {
			return true
		}
	}
	return false
}

func inExclude(file string, exclude []string) bool {
	if len(exclude) == 0 {
		return false
	}
	for _, pattern := range exclude {
		match, _ := filepath.Match(pattern, file)
		if match {
			return true
		}
	}
	return false
}

func inRestrictTo(file string, restrictTo []string) bool {
	if len(restrictTo) == 0 {
		return true
	}
	for _, pattern := range restrictTo {
		match, _ := filepath.Match(pattern, file)
		if match {
			return true
		}
	}
	return false
}

func isHeaderLine(line string) bool {
	if len(line) < 40 {
		return false
	}
	sha := line[:40]
	if _, err := hex.DecodeString(sha); err == nil {
		return true
	}
	if len(line) > 0 && line[0] == '^' && len(line) >= 41 {
		shaPart := line[1:41]
		if _, err := hex.DecodeString(shaPart); err == nil {
			return true
		}
	}
	return false
}

func parseHeader(line string) (string, int) {
	parts := strings.Split(line, " ")
	sha := parts[0]
	lines := 0
	if len(parts) >= 4 {
		lines, _ = strconv.Atoi(parts[3])
	}
	return sha, lines
}

func updateStats(sha string, info *commitInfo, file string, stats map[string]*AuthorStats, useCommitter bool,
	mu *sync.Mutex) {
	name := info.author
	if useCommitter {
		name = info.committer
	}

	mu.Lock()
	defer mu.Unlock()
	if _, ok := stats[name]; !ok {
		stats[name] = &AuthorStats{
			Lines:   0,
			Commits: make(map[string]struct{}),
			Files:   make(map[string]struct{}),
		}
	}
	stats[name].Lines += info.lines
	stats[name].Commits[sha] = struct{}{}
	stats[name].Files[file] = struct{}{}
}

func getLastCommit(file, repo, revision string) (string, error) {
	cmd := exec.Command("git", "log", "-1", "--pretty=format:%H", revision, "--", file)
	cmd.Dir = repo
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = nil

	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("failed to get last commit for file %s: %v", file, err)
	}

	return strings.TrimSpace(stdout.String()), nil
}

func getCommitAuthor(repo, commit string, useCommitter bool) (string, error) {
	format := "%aN"
	if useCommitter {
		format = "%cN"
	}
	cmd := exec.Command("git", "show", "-s", "--format="+format, commit)
	cmd.Dir = repo
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = nil

	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("failed to get author of commit %s: %v", commit, err)
	}

	return strings.TrimSpace(stdout.String()), nil
}

func handleEmptyFile(file string, args *arguments.Args, stats map[string]*AuthorStats, mu *sync.Mutex) error {
	commit, err := getLastCommit(file, args.Repository, args.Revision)
	if err != nil {
		return err
	}
	name, err := getCommitAuthor(args.Repository, commit, args.UseCommitter)
	if err != nil {
		return err
	}

	mu.Lock()
	defer mu.Unlock()
	if _, ok := stats[name]; !ok {
		stats[name] = &AuthorStats{
			Lines:   0,
			Commits: make(map[string]struct{}),
			Files:   make(map[string]struct{}),
		}
	}
	stats[name].Commits[commit] = struct{}{}
	stats[name].Files[file] = struct{}{}

	return nil
}

func GetRepoFiles(repo, revision string) ([]string, error) {
	cmd := exec.Command("git", "ls-tree", "-r", "--name-only", revision)
	cmd.Dir = repo
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = nil

	err := cmd.Run()
	if err != nil {
		return nil, fmt.Errorf("failed to get repo files: %v", err)
	}

	scanner := bufio.NewScanner(&stdout)
	var files []string
	for scanner.Scan() {
		file := scanner.Text()
		files = append(files, file)
	}

	return files, nil
}

func FilterFiles(files, languageExtensions []string, args *arguments.Args, parallelWorkersNum int) <-chan string {
	filteredFiles := make(chan string, parallelWorkersNum)

	go func() {
		if len(files) == 0 {
			close(filteredFiles)
			return
		}
		for _, file := range files {
			switch {
			case !inExtensions(file, args.Extensions),
				!inLanguageExtensions(file, languageExtensions),
				!inRestrictTo(file, args.RestrictTo),
				inExclude(file, args.Exclude):
				continue
			default:
				filteredFiles <- file
			}
		}
		close(filteredFiles)
	}()

	return filteredFiles
}

func HandleFile(file string, args *arguments.Args, stats map[string]*AuthorStats, mu *sync.Mutex) error {
	cmd := exec.Command("git", "blame", "--porcelain", args.Revision, "--", file)
	cmd.Dir = args.Repository
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = nil

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("failed to process file %s: %v", file, err)
	}

	scanner := bufio.NewScanner(&stdout)
	commits := make(map[string]*commitInfo)
	lines := 0
	sha := ""
	groupLines := 0

	for scanner.Scan() {
		line := scanner.Text()

		if isHeaderLine(line) {
			sha, groupLines = parseHeader(line)
			if groupLines != 0 {
				if _, ok := commits[sha]; !ok {
					commits[sha] = &commitInfo{}
				}
				commits[sha].lines += groupLines
				lines += groupLines
			}
		} else {
			parts := strings.SplitN(line, " ", 2)
			switch parts[0] {
			case "author":
				commits[sha].author = parts[1]
			case "committer":
				commits[sha].committer = parts[1]
			}
		}
	}

	if lines == 0 {
		return handleEmptyFile(file, args, stats, mu)
	}

	for sha, info := range commits {
		updateStats(sha, info, file, stats, args.UseCommitter, mu)
	}

	return nil
}

func SortAuthors(authors []AuthorInfo, orderBy string) {
	slices.SortFunc(authors, func(a, b AuthorInfo) int {
		key := []string{"lines", "commits", "files"}

		switch orderBy {
		case "commits":
			key = []string{"commits", "lines", "files"}
		case "files":
			key = []string{"files", "lines", "commits"}
		}

		for _, param := range key {
			var comp int
			switch param {
			case "lines":
				comp = cmp.Compare(b.Lines, a.Lines)
			case "commits":
				comp = cmp.Compare(b.Commits, a.Commits)
			case "files":
				comp = cmp.Compare(b.Files, a.Files)
			}
			if comp != 0 {
				return comp
			}
		}

		return cmp.Compare(a.Name, b.Name)
	})
}
