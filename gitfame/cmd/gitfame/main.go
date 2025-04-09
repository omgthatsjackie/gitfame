//go:build !solution

package main

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"gitlab.com/slon/shad-go/gitfame/internal/arguments"
	"gitlab.com/slon/shad-go/gitfame/internal/git"
	"gitlab.com/slon/shad-go/gitfame/internal/output"
)

func main() {
	args, err := arguments.Parse()
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}

	languageExtensions, err := arguments.GetLanguageExtensions(args.Languages)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}

	files, err := git.GetRepoFiles(args.Repository, args.Revision)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}

	parallelWorkersCount := args.Parallel
	filteredFiles := git.FilterFiles(files, languageExtensions, args, parallelWorkersCount)
	stats := make(map[string]*git.AuthorStats)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var processed atomic.Uint64

	for i := 0; i < parallelWorkersCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for file := range filteredFiles {
				err := git.HandleFile(file, args, stats, &mu)

				if err != nil {
					fmt.Fprintln(os.Stderr, err.Error())
				} else {
					processed.Add(1)
					count := processed.Load()
					if count%100 == 0 {
						fmt.Fprintf(os.Stderr, "Processed files: %d\n", count)
					}
				}
			}
		}()
	}
	wg.Wait()
	fmt.Fprintf(os.Stderr, "Processed files: %d\n\n", processed.Load())

	var authors []git.AuthorInfo
	for name, s := range stats {
		authors = append(authors, git.AuthorInfo{
			Name:    name,
			Lines:   s.Lines,
			Commits: len(s.Commits),
			Files:   len(s.Files),
		})
	}

	git.SortAuthors(authors, args.OrderBy)

	switch args.Format {
	case "tabular":
		output.Tabular(authors)
	case "csv":
		output.CSV(authors)
	case "json":
		output.JSON(authors)
	case "json-lines":
		output.JSONLines(authors)
	}
}
