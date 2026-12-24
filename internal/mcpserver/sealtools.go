package mcpserver

import (
	"context"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/kalfian/cinderseal/client"
)

// SealManager is the part of the API that AddSealTools needs. *client.Client
// implements it. Refusals should be *client.Error, so agents get useful advice.
type SealManager interface {
	List(ctx context.Context) (client.SealList, error)
	Get(ctx context.Context, id string) (client.Seal, []client.Event, error)
	Update(ctx context.Context, id string, u client.Update) (client.Seal, error)
	Burn(ctx context.Context, id string) (client.Seal, error)
}

// ManagerFunc returns the manager for the user behind a tool call.
type ManagerFunc func(context.Context, *mcp.CallToolRequest) (SealManager, error)

// AddSealTools registers list_seals, get_seal, update_seal and burn_seal. They
// never see content, link keys or passwords, so a remote server may offer them.
// managerFor runs for every call: one mcp.Server can serve many users.
func AddSealTools(s *mcp.Server, managerFor ManagerFunc) {
	t := sealTools{managerFor}
	mcp.AddTool(s, &mcp.Tool{
		Name:  "list_seals",
		Title: "List seals",
		Description: "Lists the user's own seals, newest first, with their label, access, expiry and view count. " +
			"Shows metadata only: contents, links and passwords cannot be recovered.",
		Annotations: readOnly(),
		InputSchema: inputSchema[listIn](func(p props) {
			p["status"].Enum = []any{"active", "burned", "all"}
			p["status"].Default = []byte(`"active"`)
			bounds(p["limit"], 1, 200)
			p["limit"].Default = []byte(`50`)
		}),
	}, t.list)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_seal",
		Title:       "Show a seal",
		Description: "Shows the metadata and history of one of the user's own seals: when it was opened, changed, locked or burned. Does not open it.",
		Annotations: readOnly(),
	}, t.get)
	mcp.AddTool(s, &mcp.Tool{
		Name:  "update_seal",
		Title: "Change a seal",
		Description: "Changes the label, access, view limit or expiry of one of the user's own active seals. Fields left out stay as they are. " +
			"The content, link and password cannot be changed. Access \"public\" lets anyone with the link and password open it, so use it only when the user asks.",
		// Destructive: an earlier expiry deletes the content sooner.
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: new(true), OpenWorldHint: new(false)},
		InputSchema: inputSchema[updateIn](func(p props) {
			p["access"].Enum = []any{client.AccessLogin, client.AccessPublic}
			bounds(p["maxViews"], 1, 100)
			p["label"].MaxLength = new(100)
		}),
	}, t.update)
	mcp.AddTool(s, &mcp.Tool{
		Name:  "burn_seal",
		Title: "Burn a seal",
		Description: "Permanently deletes the content of one of the user's own seals. THIS CANNOT BE UNDONE: nobody can open the seal afterwards. " +
			"Use it only when the user clearly wants this seal burned.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: new(true), OpenWorldHint: new(false)},
	}, t.burn)
}

type sealTools struct{ managerFor ManagerFunc }

type listIn struct {
	Status string `json:"status,omitempty" jsonschema:"which seals to return"`
	Limit  int    `json:"limit,omitempty" jsonschema:"the highest number of seals to return"`
}

type listOut struct {
	Seals      []client.Seal `json:"seals"`
	Matching   int           `json:"matching" jsonschema:"number of seals with this status, which can be more than were returned"`
	UsedBytes  int64         `json:"usedBytes"`
	QuotaBytes int64         `json:"quotaBytes"`
}

func (t sealTools) list(ctx context.Context, req *mcp.CallToolRequest, in listIn) (*mcp.CallToolResult, listOut, error) {
	m, err := t.managerFor(ctx, req)
	if err != nil {
		return fail[listOut](err)
	}
	all, err := m.List(ctx)
	if err != nil {
		return fail[listOut](err)
	}
	out := listOut{Seals: []client.Seal{}, UsedBytes: all.UsedBytes, QuotaBytes: all.QuotaBytes}
	for _, s := range all.Seals {
		if in.Status != "all" && s.Status != in.Status {
			continue
		}
		if out.Matching++; len(out.Seals) < in.Limit {
			out.Seals = append(out.Seals, s)
		}
	}
	return reply(out)
}

type idIn struct {
	ID string `json:"id" jsonschema:"the seal ID from create_seal or list_seals, not the link"`
}

type getOut struct {
	Seal   client.Seal    `json:"seal"`
	Events []client.Event `json:"events"`
}

func (t sealTools) get(ctx context.Context, req *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, getOut, error) {
	m, err := t.managerFor(ctx, req)
	if err != nil {
		return fail[getOut](err)
	}
	seal, events, err := m.Get(ctx, in.ID)
	if err != nil {
		return fail[getOut](err)
	}
	return reply(getOut{seal, events})
}

type updateIn struct {
	idIn
	Label           *string    `json:"label,omitempty" jsonschema:"a new label. The server can read it, so it must not contain secrets"`
	Access          *string    `json:"access,omitempty" jsonschema:"login: only signed-in users of the server; public: anyone with the link and password"`
	MaxViews        *int       `json:"maxViews,omitempty" jsonschema:"a new view limit, above the current view count. A seal for one view keeps that limit"`
	RemoveViewLimit bool       `json:"removeViewLimit,omitempty" jsonschema:"true removes the view limit"`
	ExpiresAt       *time.Time `json:"expiresAt,omitempty" jsonschema:"a new expiry as an RFC 3339 time, in the future and at most 30 days after creation"`
}

type sealOut struct {
	Seal client.Seal `json:"seal"`
}

func (t sealTools) update(ctx context.Context, req *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, sealOut, error) {
	m, err := t.managerFor(ctx, req)
	if err != nil {
		return fail[sealOut](err)
	}
	seal, err := m.Update(ctx, in.ID, client.Update{Label: in.Label, Access: in.Access, MaxViews: in.MaxViews,
		RemoveViewLimit: in.RemoveViewLimit, ExpiresAt: in.ExpiresAt})
	if err != nil {
		return fail[sealOut](err)
	}
	return reply(sealOut{seal})
}

func (t sealTools) burn(ctx context.Context, req *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, sealOut, error) {
	m, err := t.managerFor(ctx, req)
	if err != nil {
		return fail[sealOut](err)
	}
	seal, err := m.Burn(ctx, in.ID)
	if err != nil {
		return fail[sealOut](err)
	}
	return reply(sealOut{seal})
}

func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, DestructiveHint: new(false), OpenWorldHint: new(false)}
}

type props = map[string]*jsonschema.Schema

// inputSchema infers the schema of T and lets edit add limits to its fields.
func inputSchema[T any](edit func(props)) *jsonschema.Schema {
	s, err := jsonschema.For[T](nil)
	if err != nil {
		panic(err) // a mistake in the type, found by every test
	}
	edit(s.Properties)
	return s
}

func bounds(s *jsonschema.Schema, low, high float64) { s.Minimum, s.Maximum = &low, &high }
