package backend

import (
	"context"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

type Refusals string

func (r Refusals) Unsupported() error {
	return &herdr.CLIError{Code: "unsupported_method", Message: string(r)}
}

func (r Refusals) WorktreeList(context.Context, string) (*herdr.WorktreeListResult, error) {
	return nil, r.Unsupported()
}

func (r Refusals) WorktreeCreate(context.Context, string, string, string, string) (*herdr.WorktreeMutationResult, error) {
	return nil, r.Unsupported()
}

func (r Refusals) WorktreeOpen(context.Context, string, string, string, string) (*herdr.WorktreeMutationResult, error) {
	return nil, r.Unsupported()
}

func (r Refusals) WorktreeRemove(context.Context, string, bool) (*herdr.WorktreeRemoveResult, error) {
	return nil, r.Unsupported()
}

func (r Refusals) PaneRun(context.Context, string, []string) error { return r.Unsupported() }

func (r Refusals) AgentGet(context.Context, string) (*herdr.AgentInfo, error) {
	return nil, r.Unsupported()
}

func (r Refusals) StartAgent(context.Context, string, string, string, int, ...string) (string, error) {
	return "", r.Unsupported()
}

func (r Refusals) RenameAgent(context.Context, string, string) error { return r.Unsupported() }
