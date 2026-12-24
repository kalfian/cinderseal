package mcpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kalfian/cinderseal/client"
)

// reply returns out as structured content and as the same JSON in text. The
// SDK would write "&" as "\u0026" in the text, which agents copy wrongly.
func reply[T any](out T) (*mcp.CallToolResult, T, error) {
	var text bytes.Buffer
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		return nil, out, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text.String()}}}, out, nil
}

// fail turns err into a tool error, which the agent can read and act on.
func fail[T any](err error) (*mcp.CallToolResult, T, error) {
	var none T
	return nil, none, explain(err)
}

var advice = map[string]string{
	"unauthorized":             "This needs an API token. Ask the user to run \"cinderseal login\" in a terminal, or to set CINDERSEAL_TOKEN.",
	"login_required":           "This seal is only for signed-in users. It needs an API token with the seals:open scope.",
	"invalid_token":            "The API token is wrong, expired or revoked. The user makes a new one and enters it with \"cinderseal login\" in a terminal, or wherever this connection has its token, and then restarts this MCP server. Never ask for the token in this conversation.",
	"insufficient_scope":       "The API token lacks the scope for this: seals:read to list, seals:write to create, change and burn, seals:open to open login-only seals.",
	"password_change_required": "The user must first choose a new password in the web app.",
	"seal_unavailable":         "The seal does not exist, has expired, is burned, or the link is wrong. The server does not say which.",
	"seal_burned":              "The seal is burned and cannot be changed or restored.",
	"not_found":                "The user has no seal with this ID.",
	"too_large":                "The content is larger than this server allows.",
	"seal_limit":               "Burning seals that are no longer needed makes room.",
	"user_quota_exceeded":      "Burning seals that are no longer needed frees space.",
}

// explain adds what an agent can do about err.
func explain(err error) error {
	e, ok := errors.AsType[*client.Error](err)
	if !ok {
		return err
	}
	switch hint := advice[e.Code]; {
	case hint != "":
		return fmt.Errorf("%w. %s", err, hint)
	case e.Code == "wrong_password" && e.AttemptsRemaining != nil:
		return fmt.Errorf("%w. No view was used. Attempts left before the seal is locked for 15 minutes: %d. Do not guess: ask the user", err, *e.AttemptsRemaining)
	case e.Code == "seal_locked" && e.LockedUntil != nil:
		return fmt.Errorf("%w. No view was used. Try again after %s", err, e.LockedUntil.UTC().Format(time.RFC3339))
	case e.RetryAfter > 0:
		return fmt.Errorf("%w. Try again in %s", err, e.RetryAfter)
	case e.Field != "":
		return fmt.Errorf("%w. Rejected field: %s", err, e.Field)
	}
	return err
}
