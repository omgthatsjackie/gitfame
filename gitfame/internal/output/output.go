//go:build !solution

package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"text/tabwriter"

	"gitlab.com/slon/shad-go/gitfame/internal/git"
)

func Tabular(authors []git.AuthorInfo) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 1, ' ', 0)
	fmt.Fprintln(w, "Name\tLines\tCommits\tFiles")
	for _, author := range authors {
		fmt.Fprintf(
			w,
			"%s\t%d\t%d\t%d\n",
			author.Name,
			author.Lines,
			author.Commits,
			author.Files,
		)
	}
	w.Flush()
}

func CSV(authors []git.AuthorInfo) {
	w := csv.NewWriter(os.Stdout)
	_ = w.Write([]string{"Name", "Lines", "Commits", "Files"})
	for _, author := range authors {
		_ = w.Write([]string{
			author.Name,
			fmt.Sprint(author.Lines),
			fmt.Sprint(author.Commits),
			fmt.Sprint(author.Files),
		})
	}
	w.Flush()
}

func JSON(authors []git.AuthorInfo) {
	type jsonAuthorInfo struct {
		Name    string `json:"name"`
		Lines   int    `json:"lines"`
		Commits int    `json:"commits"`
		Files   int    `json:"files"`
	}
	var jsonAuthors []jsonAuthorInfo
	for _, author := range authors {
		jsonAuthors = append(jsonAuthors, jsonAuthorInfo{
			Name:    author.Name,
			Lines:   author.Lines,
			Commits: author.Commits,
			Files:   author.Files,
		})
	}
	data, _ := json.Marshal(jsonAuthors)
	fmt.Println(string(data))
}

func JSONLines(authors []git.AuthorInfo) {
	type jsonAuthorInfo struct {
		Name    string `json:"name"`
		Lines   int    `json:"lines"`
		Commits int    `json:"commits"`
		Files   int    `json:"files"`
	}
	for _, author := range authors {
		data, _ := json.Marshal(jsonAuthorInfo{
			Name:    author.Name,
			Lines:   author.Lines,
			Commits: author.Commits,
			Files:   author.Files,
		})
		fmt.Println(string(data))
	}
}
