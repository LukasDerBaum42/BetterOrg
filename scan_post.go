package main

import (
	"github.com/BurntSushi/toml"
    "strings"
    "os"
    "path/filepath"
    "BetterOrg/src"
    // "strconv"
    "fmt"
)

type Post = src.Post

type FrontMatter = src.FrontMatter


func splitFrontMatter(md string) (FrontMatter, string) {
    parts := strings.SplitN(md, "+++", 3)

    if len(parts) < 3 {
        return FrontMatter{}, md
    }

    rawTOML := parts[1]
    content := parts[2]

    var fm FrontMatter
    toml.Decode(rawTOML, &fm)

    return fm, content
}

func validateFrontMatter(fm FrontMatter) bool {
	return fm.Title != "" &&
		fm.Author != "" &&
		fm.Date != ""
}

func LoadPosts(postsDir string) ([]Post, error) {
	var posts []Post

	entries, err := os.ReadDir(postsDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		postPath := filepath.Join(postsDir, entry.Name())

		if post, ok := loadPost(postPath); ok {
			posts = append(posts, post)
		}
	}

	return posts, nil
}

func loadPost(postPath string) (Post, bool) {
	indexPath := filepath.Join(postPath, "index.md")

	// required files/folders
	required := []string{
		indexPath,
		filepath.Join(postPath, "images"),
		filepath.Join(postPath, "comments"),
	}

	for _, p := range required {
		if _, err := os.Stat(p); err != nil {
			return Post{}, false
		}
	}

	data, err := os.ReadFile(indexPath)
	if err != nil {
		return Post{}, false
	}

	fm, content := splitFrontMatter(string(data))

	if !validateFrontMatter(fm) {
		return Post{}, false
	}

	return Post{
		ID:          filepath.Base(postPath),
		Path:        postPath,
		FrontMatter: fm,
		Content:     content,
	}, true
}

func LoadPost(id string) (Post, error) {
	postDir := filepath.Join("data/posts", id)

	indexPath := filepath.Join(postDir, "index.md")

	data, err := os.ReadFile(indexPath)
	if err != nil {
		return Post{}, err
	}

	fm, content := splitFrontMatter(string(data))

	if !validateFrontMatter(fm) {
		return Post{}, fmt.Errorf("invalid front matter")
	}

	return Post{
		ID:          id,
		Path:        postDir,
		FrontMatter: fm,
		Content:     content,
	}, nil
}




func SavePost(p Post) error {
	postDir := filepath.Join("data/posts", p.ID)

	if err := os.MkdirAll(filepath.Join(postDir, "images"), 0755); err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Join(postDir, "comments"), 0755); err != nil {
		return err
	}

	var buf strings.Builder

	buf.WriteString("+++\n")

	fm := p.FrontMatter

	buf.WriteString(fmt.Sprintf("Title = \"%s\"\n", fm.Title))
	buf.WriteString(fmt.Sprintf("Author = \"%s\"\n", fm.Author))
	buf.WriteString(fmt.Sprintf("Date = \"%s\"\n", fm.Date))

	buf.WriteString("Tags = [")
	for i, t := range fm.Tags {
		buf.WriteString(fmt.Sprintf("\"%s\"", t))
		if i < len(fm.Tags)-1 {
			buf.WriteString(", ")
		}
	}
	buf.WriteString("]\n")

	buf.WriteString("AssignedTo = [")
	for i, a := range fm.AssignedTo {
		buf.WriteString(fmt.Sprintf("\"%s\"", a))
		if i < len(fm.AssignedTo)-1 {
			buf.WriteString(", ")
		}
	}
	buf.WriteString("]\n")

	buf.WriteString("+++\n\n")

	buf.WriteString(p.Content)

	filePath := filepath.Join(postDir, "index.md")
	return os.WriteFile(filePath, []byte(buf.String()), 0644)
}