package web

import (
	"html/template"
	"log"
	"net/http"
	"path/filepath"
	"src/internal/utils"
	"strconv"
)

//--------------------------------------------------------------------------------------|

const (
	defaultTemplateDir = "assets/templates/"
	defaultStaticDir   = "assets/static/"
)

//--------------------------------------------------------------------------------------|

type TemplateStore struct {
	templates map[string]*template.Template
}

//--------------------------------------------------------------------------------------|

func NewTemplateStore() (*TemplateStore, error) {
	dir := utils.Getenv("TEMPLATE_DIR", defaultTemplateDir)
	layout := filepath.Join(dir, "layout.html")

	tmpls := map[string][]string{
		"post.html":            {layout, filepath.Join(dir, "post.html"), filepath.Join(dir, "like_dislike.html"), filepath.Join(dir, "comments.html")},
		"posts.html":           {layout, filepath.Join(dir, "posts.html"), filepath.Join(dir, "like_dislike.html")},
		"login.html":           {layout, filepath.Join(dir, "login.html")},
		"register.html":        {layout, filepath.Join(dir, "register.html")},
		"categories.html":      {layout, filepath.Join(dir, "categories.html")},
		"create_post.html":     {layout, filepath.Join(dir, "create_post.html")},
		"category_create.html": {layout, filepath.Join(dir, "category_create.html")},
	}

	parsed := make(map[string]*template.Template)
	for name, files := range tmpls {
		t, err := template.ParseFiles(files...)
		if err != nil {
			return nil, err
		}
		parsed[name] = t
	}

	return &TemplateStore{templates: parsed}, nil
}

//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) RenderTemplate(w http.ResponseWriter, name string, data any) error {
	t, ok := ts.templates[name]
	if !ok {
		http.Error(w, "Template not found", http.StatusInternalServerError)
		return nil
	}
	err := t.ExecuteTemplate(w, "layout", data)
	if err != nil {
		log.Printf("[error] %s", err)
	}
	return err
}

//--------------------------------------------------------------------------------------|

func FileServer() http.Handler {
	return http.FileServer(http.Dir(utils.Getenv("STATIC_DIR", defaultStaticDir)))
}

//--------------------------------------------------------------------------------------|

func GetLimitOffset(r *http.Request) (int, int) {
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 {
		limit = 10
	}
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < 0 {
		offset = 0
	}
	return limit, offset
}
