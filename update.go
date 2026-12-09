package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const repoAPI = "https://api.github.com/repos/raylison100/tokenscope"

type updateInfo struct {
	Current   string   `json:"current"`
	Latest    string   `json:"latest"`
	Available bool     `json:"available"`
	Changes   []string `json:"changes"`
	URL       string   `json:"url"`
	Plugin    bool     `json:"self_update"`
}

var updateCache struct {
	sync.Mutex
	at   time.Time
	info updateInfo
}

// checkUpdate returns the newest published version and what changed since the running one, asking GitHub at most once an hour.
func checkUpdate() updateInfo {
	info := cachedUpdate()
	info.Plugin = pluginDataDir() != ""
	return info
}

// cachedUpdate asks GitHub for the newest release, reusing the answer for an hour.
func cachedUpdate() updateInfo {
	updateCache.Lock()
	defer updateCache.Unlock()
	if !updateCache.at.IsZero() && time.Since(updateCache.at) < time.Hour {
		return updateCache.info
	}
	info := updateInfo{Current: version, Changes: []string{}}
	updateCache.at = time.Now()
	if version == "dev" || os.Getenv("TOKENSCOPE_NO_UPDATE_CHECK") != "" {
		updateCache.info = info
		return info
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := githubGet(repoAPI+"/releases/latest", &rel); err != nil || rel.TagName == "" {
		updateCache.at = time.Now().Add(-50 * time.Minute)
		updateCache.info = info
		return info
	}
	info.Latest, info.URL = rel.TagName, rel.HTMLURL
	info.Available = olderVersion(version, rel.TagName)
	if info.Available {
		var cmp struct {
			Commits []struct {
				Commit struct {
					Message string `json:"message"`
				} `json:"commit"`
			} `json:"commits"`
		}
		if githubGet(repoAPI+"/compare/v"+strings.TrimPrefix(version, "v")+"..."+rel.TagName, &cmp) == nil {
			for i := len(cmp.Commits) - 1; i >= 0 && len(info.Changes) < 30; i-- {
				subject, _, _ := strings.Cut(cmp.Commits[i].Commit.Message, "\n")
				if subject = strings.TrimSpace(subject); subject != "" && !strings.HasPrefix(subject, "Merge ") {
					info.Changes = append(info.Changes, subject)
				}
			}
		}
	}
	updateCache.info = info
	return info
}

// githubGet reads a JSON document from the GitHub API.
func githubGet(url string, v any) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "tokenscope")
	req.Header.Set("Accept", "application/vnd.github+json")
	c := http.Client{Timeout: 5 * time.Second}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("github respondeu %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(v)
}
