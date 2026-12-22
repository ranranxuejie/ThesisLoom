package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"thesisloom/internal/auth"
	"thesisloom/internal/paths"
	"thesisloom/internal/swarm"
)

type adminProjectRow struct {
	Name         string `json:"name"`
	Owner        string `json:"owner,omitempty"`
	Title        string `json:"title,omitempty"`
	WordCount    int    `json:"word_count"`
	SectionCount int    `json:"section_count"`
	UpdatedAt    string `json:"updated_at,omitempty"`
	Origin       string `json:"origin,omitempty"`
	Readonly     bool   `json:"readonly,omitempty"`
	Running      bool   `json:"running,omitempty"`
}

type adminUserRow struct {
	Username  string            `json:"username"`
	CreatedAt string            `json:"created_at,omitempty"`
	IsAdmin   bool              `json:"is_admin"`
	Projects  []adminProjectRow `json:"projects"`
}

// handleAdminGET serves the read-only admin console data. Access is restricted
// to authenticated administrators; the normal session cookie and login form are
// the only entry point.
func handleAdminGET(w http.ResponseWriter, r *http.Request, p string) bool {
	if p != "/api/admin/overview" && p != "/api/admin/users" {
		return false
	}
	if !auth.IsPublicMode() {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "code": "ADMIN_PUBLIC_MODE_ONLY",
			"message": "管理后台仅在公网多用户模式可用。",
		})
		return true
	}
	user := auth.UsernameFromRequest(r)
	if user == "" || !auth.IsAdminUsername(user) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "code": "ADMIN_REQUIRED",
			"message": "需要管理员账号才能查看此页面。",
		})
		return true
	}

	users := auth.ListUsers()
	byName := make(map[string]*adminUserRow, len(users))
	order := make([]string, 0, len(users))
	for _, u := range users {
		byName[u.Username] = &adminUserRow{
			Username: u.Username, CreatedAt: u.CreatedAt, IsAdmin: u.IsAdmin,
			Projects: []adminProjectRow{},
		}
		order = append(order, u.Username)
	}

	projects := listAllProjectsForAdmin(users)
	for i := range projects {
		row := projects[i]
		target, ok := byName[row.Owner]
		if !ok {
			// Keep legacy/unowned projects visible instead of silently dropping them.
			target = &adminUserRow{Username: row.Owner, Projects: []adminProjectRow{}}
			byName[row.Owner] = target
			order = append(order, row.Owner)
		}
		target.Projects = append(target.Projects, row)
	}
	for _, row := range byName {
		sort.SliceStable(row.Projects, func(i, j int) bool {
			return row.Projects[i].UpdatedAt > row.Projects[j].UpdatedAt
		})
	}
	outUsers := make([]adminUserRow, 0, len(order))
	for _, name := range order {
		outUsers = append(outUsers, *byName[name])
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"generated_at": time.Now().Format(time.RFC3339),
		"viewer":       user,
		"users":        outUsers,
		"totals": map[string]any{
			"users": len(users), "projects": len(projects),
		},
	})
	return true
}

func listAllProjectsForAdmin(users []auth.UserSummary) []adminProjectRow {
	// Longest username first, so u_a__b__project matches user "a__b" rather
	// than user "a".
	sortedUsers := append([]auth.UserSummary(nil), users...)
	sort.SliceStable(sortedUsers, func(i, j int) bool {
		return len(sortedUsers[i].Username) > len(sortedUsers[j].Username)
	})

	out := make([]adminProjectRow, 0)
	for _, scoped := range paths.ListProjects() {
		safe := paths.SafeProjectName(scoped)
		owner := ""
		display := scoped
		for _, u := range sortedUsers {
			prefix := "u_" + u.Username + "__"
			if strings.HasPrefix(scoped, prefix) {
				owner = u.Username
				display = strings.TrimPrefix(scoped, prefix)
				break
			}
		}
		if owner == "" && strings.HasPrefix(scoped, "u_") {
			if idx := strings.Index(scoped[2:], "__"); idx > 0 {
				owner = scoped[2 : 2+idx]
				display = scoped[2+idx+2:]
			}
		}
		row := adminProjectRow{
			Name: display, Owner: owner,
			Origin:   projectOrigin(safe),
			Readonly: auth.IsPublicMode() && projectOrigin(safe) == "demo",
			Running:  swarm.DefaultManager.IsRunning(safe),
		}
		bbPath := filepath.Join(paths.ProjectsDir(), safe, "v3_blackboard.json")
		if raw, err := os.ReadFile(bbPath); err == nil {
			var minimal struct {
				Title    string `json:"title"`
				Updated  string `json:"updated_at"`
				Sections []struct {
					WordCount int    `json:"word_count"`
					Content   string `json:"content"`
				} `json:"sections"`
			}
			if json.Unmarshal(raw, &minimal) == nil {
				row.Title = minimal.Title
				row.UpdatedAt = minimal.Updated
				row.SectionCount = len(minimal.Sections)
				for _, s := range minimal.Sections {
					if s.WordCount > 0 {
						row.WordCount += s.WordCount
					} else {
						row.WordCount += len([]rune(strings.TrimSpace(s.Content)))
					}
				}
			}
		}
		if st, err := os.Stat(bbPath); err == nil {
			if row.UpdatedAt == "" {
				row.UpdatedAt = st.ModTime().Format(time.RFC3339)
			}
		}
		out = append(out, row)
	}
	return out
}
