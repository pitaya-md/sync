package agent

import (
	"testing"

	"github.com/google/uuid"
	"github.com/pitaya-md/sync/internal/domain"
	"github.com/stretchr/testify/assert"
)

func TestARunNextToAMissingVersionIsNotGuessed(t *testing.T) {
	agentID, person := uuid.New(), uuid.New()
	version := func(number int, device uuid.UUID) domain.FileVersion {
		return domain.FileVersion{Version: number, DeviceID: device}
	}
	purged := version(3, person)
	purged.Purged = true
	unknown := domain.AgentRun{Start: domain.RunStartUnknown, FirstVersion: 9, LastVersion: 9}

	cases := map[string]struct {
		versions []domain.FileVersion
		known    map[int]domain.EventType
		want     []domain.AgentRun
	}{
		"the oldest kept version": {[]domain.FileVersion{version(9, agentID)}, nil, []domain.AgentRun{unknown}},
		"a gap without an event":  {[]domain.FileVersion{version(3, person), version(9, agentID)}, nil, []domain.AgentRun{unknown}},
		"a cleaned version":       {[]domain.FileVersion{purged, version(9, agentID)}, map[int]domain.EventType{4: "x", 5: "x", 6: "x", 7: "x", 8: "x"}, []domain.AgentRun{unknown}},
		"a gap inside the run": {
			[]domain.FileVersion{version(1, person), version(2, agentID), version(9, agentID)}, nil,
			[]domain.AgentRun{unknown, {Start: domain.RunStartChanged, BeforeVersion: 1, FirstVersion: 2, LastVersion: 2}},
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, test.want, agentRuns(test.versions, test.known, agentID))
		})
	}
}
