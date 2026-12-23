package exporters

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxResponse bounds one answer read from the API.
const maxResponse = 8 << 20

// GitHub reads one pull request over the REST API. It only reads, and reads
// one page of 100 of each list: a longer pull request is cut short.
type GitHub struct {
	Base   string // the API root
	Token  string
	Client *http.Client
}

func (g GitHub) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(g.Base, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if g.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	res, err := g.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // read only
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("github: GET %s: %s", path, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, maxResponse)).Decode(into)
}

type apiCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message   string `json:"message"`
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
	Author struct {
		Type string `json:"type"`
	} `json:"author"`
	Files []struct {
		Filename string `json:"filename"`
		Patch    string `json:"patch"`
	} `json:"files"`
}

// agentWrote reads the marks an agent's commit carries: a bot author, or a
// co-author trailer naming one. A commit with neither is taken for a
// person's.
func agentWrote(c apiCommit) bool {
	m := strings.ToLower(c.Commit.Message)
	return c.Author.Type == "Bot" || strings.Contains(m, "co-authored-by: claude") || strings.Contains(m, "generated with [claude code]")
}

func (g GitHub) commit(ctx context.Context, repo, sha string) (Commit, []Check, error) {
	var full apiCommit
	if err := g.get(ctx, "/repos/"+repo+"/commits/"+url.PathEscape(sha), &full); err != nil {
		return Commit{}, nil, err
	}
	m := Commit{SHA: full.SHA, Agent: agentWrote(full), Message: full.Commit.Message, At: full.Commit.Committer.Date}
	for _, f := range full.Files {
		m.Files = append(m.Files, File{Path: f.Filename, Patch: f.Patch})
	}
	var runs struct {
		CheckRuns []struct {
			Name        string    `json:"name"`
			Conclusion  string    `json:"conclusion"`
			CompletedAt time.Time `json:"completed_at"`
			Output      struct {
				Summary string `json:"summary"`
				Text    string `json:"text"`
			} `json:"output"`
		} `json:"check_runs"`
	}
	if err := g.get(ctx, "/repos/"+repo+"/commits/"+url.PathEscape(sha)+"/check-runs?per_page=100", &runs); err != nil {
		return Commit{}, nil, err
	}
	var checks []Check
	for _, r := range runs.CheckRuns {
		checks = append(checks, Check{Name: r.Name, Conclusion: r.Conclusion, HeadSHA: m.SHA, At: r.CompletedAt,
			Log: strings.TrimSpace(r.Output.Summary + "\n" + r.Output.Text)})
	}
	return m, checks, nil
}

// Pull fetches pull request pr of repo, "owner/name".
func (g GitHub) Pull(ctx context.Context, repo string, pr int) (Bundle, error) {
	b := Bundle{Repo: "github.com/" + repo, PR: pr}
	at := fmt.Sprintf("/repos/%s/pulls/%d", repo, pr)
	var head struct {
		Title string `json:"title"`
	}
	var list []apiCommit
	var notes []struct {
		ID          int64     `json:"id"`
		Association string    `json:"author_association"`
		Body        string    `json:"body"`
		Path        string    `json:"path"`
		CreatedAt   time.Time `json:"created_at"`
	}
	for path, into := range map[string]any{at: &head, at + "/commits?per_page=100": &list, at + "/comments?per_page=100": &notes} {
		if err := g.get(ctx, path, into); err != nil {
			return b, err
		}
	}
	b.Title = head.Title
	for _, n := range notes {
		b.Comments = append(b.Comments, Comment{ID: fmt.Sprint(n.ID), Association: n.Association, Body: n.Body, Path: n.Path, At: n.CreatedAt})
	}
	for _, c := range list {
		m, checks, err := g.commit(ctx, repo, c.SHA)
		if err != nil {
			return b, err
		}
		b.Commits, b.Checks = append(b.Commits, m), append(b.Checks, checks...)
	}
	return b, nil
}
