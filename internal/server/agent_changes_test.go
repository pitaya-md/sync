package server_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type listedRun struct {
	Start  string `json:"start"`
	Before *int   `json:"before_version"`
	First  int    `json:"first_version"`
	Last   int    `json:"last_version"`
}

type listedChange struct {
	Path           string      `json:"path"`
	Version        int         `json:"version"`
	Deleted        bool        `json:"deleted"`
	DeletedByAgent bool        `json:"deleted_by_agent"`
	MovedFrom      *string     `json:"moved_from"`
	Runs           []listedRun `json:"runs"`
}

func listChanges(t *testing.T, stack *stackClient, vaultID, agentID, query string, headers map[string]string) (map[string]listedChange, *string) {
	t.Helper()
	rec := stack.do(http.MethodGet, "/vaults/v1/"+vaultID+"/agents/"+agentID+"/changes"+query, nil, headers)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var page struct {
		Changes    []listedChange `json:"changes"`
		NextCursor *string        `json:"next_cursor"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	changes := make(map[string]listedChange, len(page.Changes))
	for _, change := range page.Changes {
		changes[change.Path] = change
	}
	return changes, page.NextCursor
}

func TestTheChangesOfAnAgentKeepWhatPeopleWroteApart(t *testing.T) {
	stack := newProtectedStack(t, map[string]string{"PITAYA_PROTECTION": "off"})
	headers := stack.session("agent-changes@example.com")
	vaultID := stack.vault(headers)
	person := agentFiles{t, stack, vaultID, headers}
	auth := random32(t)
	id, _, _ := createAgent(t, stack, headers, vaultID, auth, map[string]any{"mode": "edit", "all_folders": true, "folders": []string{}})
	agent := agentFiles{t, stack, vaultID, exchangeAgent(t, stack, id, auth)}
	saved := func(code int) {
		t.Helper()
		require.Contains(t, []int{http.StatusOK, http.StatusCreated, http.StatusNoContent}, code)
	}
	before := func(version int) *int { return &version }

	saved(person.write("three.md", "0", "p1").Code)
	saved(agent.write("three.md", "1", "a2").Code)
	saved(agent.write("three.md", "2", "a3").Code)
	saved(person.write("three.md", "3", "p4").Code)
	saved(agent.write("three.md", "4", "a5").Code)
	saved(person.rename("three.md", "Folder/three.md", nil).Code)
	saved(agent.write("Folder/three.md", "6", "a7").Code)
	saved(person.write("Folder/three.md", "7", "p8").Code)
	saved(agent.write("Folder/three.md", "8", "a9").Code)

	saved(person.write("moved.md", "0", "p").Code)
	saved(person.write(".pitaya/comments/moved.md.json", "0", "{}").Code)
	saved(agent.rename("moved.md", "In/moved.md", 1).Code)
	saved(agent.rename("In/moved.md", "Out/moved.md", 2).Code)

	saved(person.write("settled.md", "0", "p").Code)
	saved(agent.rename("settled.md", "In/settled.md", 1).Code)
	saved(person.rename("In/settled.md", "Mine/settled.md", nil).Code)

	saved(person.write("gone.md", "0", "p").Code)
	saved(agent.remove("gone.md", "1").Code)

	saved(person.write("again.md", "0", "old").Code)
	saved(person.remove("again.md", "1").Code)
	saved(agent.write("again.md", "0", "new").Code)

	saved(agent.write("new.md", "0", "a").Code)
	saved(person.write("untouched.md", "0", "p").Code)

	changes, next := listChanges(t, stack, vaultID, id, "", headers)
	assert.Nil(t, next)
	assert.Len(t, changes, 5)
	assert.Equal(t, []listedRun{{"changed", before(8), 9, 9}, {"changed", before(4), 5, 7}, {"changed", before(1), 2, 3}}, changes["Folder/three.md"].Runs)
	assert.Nil(t, changes["Folder/three.md"].MovedFrom)
	assert.Equal(t, "moved.md", *changes["Out/moved.md"].MovedFrom)
	assert.Empty(t, changes["Out/moved.md"].Runs)
	assert.True(t, changes["gone.md"].DeletedByAgent)
	assert.Equal(t, []listedRun{{"created", nil, 3, 3}}, changes["again.md"].Runs)
	assert.Equal(t, []listedRun{{"created", nil, 1, 1}}, changes["new.md"].Runs)

	first, next := listChanges(t, stack, vaultID, id, "?limit=2", headers)
	require.NotNil(t, next)
	assert.Len(t, first, 2)
	assert.Contains(t, first, "Folder/three.md")

	saved(stack.do(http.MethodDelete, "/vaults/v1/"+vaultID+"/agents/"+id, nil, headers).Code)
	ended, _ := listChanges(t, stack, vaultID, id, "", headers)
	assert.Len(t, ended, 5)

	path := "/vaults/v1/" + vaultID + "/agents/" + id + "/changes"
	assert.Equal(t, http.StatusForbidden, stack.do(http.MethodGet, path, nil, stack.session("stranger@example.com")).Code)
	assert.NotEqual(t, http.StatusOK, stack.do(http.MethodGet, path, nil, agent.headers).Code)
}
