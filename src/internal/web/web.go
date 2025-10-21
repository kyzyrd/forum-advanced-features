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
	templates *template.Template
}

//--------------------------------------------------------------------------------------|

func NewTemplateStore() (*TemplateStore, error) {
	templateDir := utils.Getenv("TEMPLATE_DIR", defaultTemplateDir)

	pattern := filepath.Join(templateDir, "layout.html")
	tmpl, err := template.ParseFiles(pattern)
	if err != nil {
		return nil, err
	}
	return &TemplateStore{templates: tmpl}, nil
}

//--------------------------------------------------------------------------------------|

func (ts *TemplateStore) RenderTemplate(w http.ResponseWriter, name string, data any) error {
	baseTmp := filepath.Join(utils.Getenv("TEMPLATE_DIR", defaultTemplateDir), "layout.html")
	contenTmp := filepath.Join(utils.Getenv("TEMPLATE_DIR", defaultTemplateDir), name)

	var tmp *template.Template
	var err error

	switch name {
	case "post.html":
		likeTmp := filepath.Join(utils.Getenv("TEMPLATE_DIR", defaultTemplateDir), "like_dislike.html")
		commentTmp := filepath.Join(utils.Getenv("TEMPLATE_DIR", defaultTemplateDir), "comments.html")
		tmp, err = template.ParseFiles(baseTmp, contenTmp, likeTmp, commentTmp)
	case "posts.html":
		likeTmp := filepath.Join(utils.Getenv("TEMPLATE_DIR", defaultTemplateDir), "like_dislike.html")
		tmp, err = template.ParseFiles(baseTmp, contenTmp, likeTmp)
	default:
		tmp, err = template.ParseFiles(baseTmp, contenTmp)
	}

	if err != nil {
		log.Println("second err")
		return err
	}
	err = tmp.ExecuteTemplate(w, "layout", data)
	if err != nil {
		log.Println("first err", err)
		return err
	}
	return nil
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
