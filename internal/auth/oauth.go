package auth

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"forum/internal/models"
	"forum/internal/web"
)

//--------------------------------------------------------------------------------------|

type OAuthConfig struct {
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURI  string
	GithubClientID     string
	GithubClientSecret string
	ForceHTTPS         bool
}

type OAuthUser struct {
	ID    json.Number `json:"id"`
	Email string      `json:"email"`
	Name  string      `json:"name"`
	Login string      `json:"login"`
}

//--------------------------------------------------------------------------------------|

const (
	googleAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL = "https://oauth2.googleapis.com/token"
	googleUserURL  = "https://www.googleapis.com/oauth2/v2/userinfo"

	githubAuthURL  = "https://github.com/login/oauth/authorize"
	githubTokenURL = "https://github.com/login/oauth/access_token"
	githubUserURL  = "https://api.github.com/user"
	githubEmailURL = "https://api.github.com/user/emails"
)

//--------------------------------------------------------------------------------------|

func (h *Handler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	if h.OAuthCfg.GoogleClientID == "" {
		http.Error(w, "Google Client ID not configured", http.StatusInternalServerError)
		return
	}

	authURL := fmt.Sprintf("%s?client_id=%s&redirect_uri=%s&response_type=code&scope=email%%20profile", googleAuthURL, h.OAuthCfg.GoogleClientID, h.OAuthCfg.GoogleRedirectURI)
	http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
}

//--------------------------------------------------------------------------------------|

func (h *Handler) GoogleCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "No code in request", http.StatusBadRequest)
		return
	}

	googleUser, err := exchangeGoogleCode(code, h.OAuthCfg.GoogleClientID, h.OAuthCfg.GoogleClientSecret, h.OAuthCfg.GoogleRedirectURI)
	if err != nil {
		log.Printf("Google OAuth exchange failed: %v", err)
		web.InternalServerError(w, r, h.Templates, err, &models.UserIdentity{ID: 0, Role: models.RoleUser})
		return
	}

	h.handleOAuthLogin(w, r, "google", googleUser)
}

//--------------------------------------------------------------------------------------|

func exchangeGoogleCode(code, clientID, clientSecret, redirectURI string) (OAuthUser, error) {
	resp, err := http.PostForm(googleTokenURL, map[string][]string{
		"code":          {code},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"redirect_uri":  {redirectURI},
		"grant_type":    {"authorization_code"},
	})
	if err != nil {
		return OAuthUser{}, err
	}
	defer resp.Body.Close()

	var tokenData struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenData); err != nil {
		return OAuthUser{}, err
	}

	userResp, err := http.Get(googleUserURL + "?access_token=" + tokenData.AccessToken)
	if err != nil {
		return OAuthUser{}, err
	}
	defer userResp.Body.Close()

	var googleUser OAuthUser
	if err := json.NewDecoder(userResp.Body).Decode(&googleUser); err != nil {
		return OAuthUser{}, err
	}
	return googleUser, nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) GithubLogin(w http.ResponseWriter, r *http.Request) {
	if h.OAuthCfg.GithubClientID == "" {
		http.Error(w, "GitHub Client ID not configured", http.StatusInternalServerError)
		return
	}

	authURL := fmt.Sprintf("%s?client_id=%s&scope=user:email", githubAuthURL, h.OAuthCfg.GithubClientID)
	http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
}

//--------------------------------------------------------------------------------------|

func (h *Handler) GithubCallback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "No code in request", http.StatusBadRequest)
		return
	}

	githubUser, err := exchangeGithubCode(code, h.OAuthCfg.GithubClientID, h.OAuthCfg.GithubClientSecret)
	if err != nil {
		log.Printf("GitHub OAuth exchange failed: %v", err)
		web.InternalServerError(w, r, h.Templates, err, &models.UserIdentity{ID: 0, Role: models.RoleUser})
		return
	}

	h.handleOAuthLogin(w, r, "github", githubUser)
}

//--------------------------------------------------------------------------------------|

func exchangeGithubCode(code, clientID, clientSecret string) (OAuthUser, error) {
	req, _ := http.NewRequest("POST", githubTokenURL, nil)
	q := req.URL.Query()
	q.Add("client_id", clientID)
	q.Add("client_secret", clientSecret)
	q.Add("code", code)
	req.URL.RawQuery = q.Encode()
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return OAuthUser{}, err
	}
	defer resp.Body.Close()

	var tokenData struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenData); err != nil {
		return OAuthUser{}, err
	}

	userReq, _ := http.NewRequest("GET", githubUserURL, nil)
	userReq.Header.Set("Authorization", "token "+tokenData.AccessToken)
	userResp, err := http.DefaultClient.Do(userReq)
	if err != nil {
		return OAuthUser{}, err
	}
	defer userResp.Body.Close()

	var githubUser OAuthUser
	if err := json.NewDecoder(userResp.Body).Decode(&githubUser); err != nil {
		return OAuthUser{}, err
	}

	if githubUser.Email == "" {
		emailReq, _ := http.NewRequest("GET", githubEmailURL, nil)
		emailReq.Header.Set("Authorization", "token "+tokenData.AccessToken)
		emailResp, err := http.DefaultClient.Do(emailReq)
		if err == nil {
			defer emailResp.Body.Close()
			var emails []struct {
				Email   string `json:"email"`
				Primary bool   `json:"primary"`
			}
			if err := json.NewDecoder(emailResp.Body).Decode(&emails); err == nil {
				for _, e := range emails {
					if e.Primary {
						githubUser.Email = e.Email
						break
					}
				}
			}
		}
	}
	return githubUser, nil
}

//--------------------------------------------------------------------------------------|

func (h *Handler) handleOAuthLogin(w http.ResponseWriter, r *http.Request, provider string, oUser OAuthUser) {
	ctx := r.Context()

	user, err := h.Repo.GetByOAuthID(ctx, provider, oUser.ID.String())
	if err != nil {
		web.InternalServerError(w, r, h.Templates, err, &models.UserIdentity{ID: 0, Role: models.RoleUser})
		return
	}

	if user == nil {
		user, err = h.Repo.GetByEmail(ctx, oUser.Email)
		if err != nil {
			web.InternalServerError(w, r, h.Templates, err, &models.UserIdentity{ID: 0, Role: models.RoleUser})
			return
		}

		if user == nil {
			username := oUser.Name
			if username == "" {
				username = oUser.Login
			}
			if username == "" {
				username = oUser.Email
			}

			user, err = h.Repo.CreateOAuthUser(ctx, username, oUser.Email, provider, oUser.ID.String())
			if err != nil {
				web.InternalServerError(w, r, h.Templates, err, &models.UserIdentity{ID: 0, Role: models.RoleUser})
				return
			}
		} else {
			if err := h.Repo.LinkOAuth(ctx, user.ID, provider, oUser.ID.String()); err != nil {
				web.InternalServerError(w, r, h.Templates, err, &models.UserIdentity{ID: 0, Role: models.RoleUser})
				return
			}
		}
	}

	h.handleSuccessfulLogin(w, r, user.ID, user.Role)
}
