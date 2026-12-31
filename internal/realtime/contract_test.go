package realtime

import (
	"testing"

	"github.com/pitaya-md/sync/internal/apidocs"
	"github.com/pitaya-md/sync/internal/apidocs/apidocstest"
)

func TestOpenAPIContract(t *testing.T) {
	spec := apidocs.Generate(RegisterOpenAPI)
	apidocstest.AssertMatches(t, spec, "CollabPeer", collabPeer{})
	apidocstest.AssertMatches(t, spec, "CollabMessage", collabMessage{})
	apidocstest.AssertMatches(t, spec, "FilePresence", filePresence{})
	apidocstest.AssertMatches(t, spec, "CreateCollabTicketRequest", createCollabTicketRequest{})
	apidocstest.AssertMatches(t, spec, "CreateCollabTicketResponse", createCollabTicketResponse{})
}
