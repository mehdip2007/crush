package acp

import (
	"context"
	"io"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/agent/tools"
	"github.com/charmbracelet/crush/internal/message"
	sess "github.com/charmbracelet/crush/internal/session"
)

// noProject is a project no Crush runs, of which only the path is asked.
type noProject struct{ project }

func (noProject) Path() string { return "" }

// connectHost connects a client to a session no Crush runs, so that a test
// decides when the events of a tool call come and when its command runs.
func connectHost(t *testing.T) (*client, *session, *host) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	t.Cleanup(func() {
		_ = inW.Close()
		_ = outW.Close()
	})
	c := &client{}
	acp.NewClientSideConnection(c, inW, outR)
	a := &agent{ctx: t.Context()}
	a.conn = acp.NewAgentSideConnection(a, outW, inR)
	s := &session{id: "s", a: a, w: &workspace{p: noProject{}}}
	s.reset(sess.Session{}, "", true)
	return c, s, &host{a: a, s: s}
}

// hear has the session hear of messages, as their events do.
func (s *session) hear(msgs ...message.Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range msgs {
		s.messageLocked(m, false)
	}
}

// A tool call's events and its command come from different sources, so either
// can be ahead of the other. The call shows the client's terminal either way.
func TestTerminalsAndEventsInAnyOrder(t *testing.T) {
	t.Parallel()
	call := message.Message{ID: "call", Role: message.Assistant, Parts: []message.ContentPart{
		message.ToolCall{ID: "tc", Name: tools.BashToolName, Input: `{"command":"it"}`, Finished: true},
	}}
	result := message.Message{ID: "result", Role: message.Tool, Parts: []message.ContentPart{
		message.ToolResult{ToolCallID: "tc", Name: tools.BashToolName, Content: "what it printed"},
	}}
	shown := func(c *client) callState { return callOf(c.updates("s"), "tc") }
	// start runs a command that the end of the test cancels, and returns a
	// channel that is closed once it returned.
	start := func(t *testing.T, h *host, command string) <-chan struct{} {
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			_, _ = h.RunCommand(ctx, tools.CommandRequest{ToolCallID: "tc", Command: command})
		}()
		t.Cleanup(func() {
			cancel()
			<-ended
		})
		return ended
	}
	// awaited waits until the client is asked for the command's exit. What
	// it is told of the terminal at first, it was told by then.
	awaited := func(t *testing.T, c *client) {
		eventually(t, func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return len(c.awaited) == 1
		}, "the command never ran")
	}

	t.Run("the command is ahead", func(t *testing.T) {
		t.Parallel()
		c, s, h := connectHost(t)
		start(t, h, "sleep 300")
		awaited(t, c)
		require.Empty(t, c.updates("s"), "the client was told of a call it does not know")
		s.hear(call)
		eventually(t, func() bool { return shown(c).content != nil }, "the terminal was not shown")
		require.Equal(t, "term-1", string(shown(c).content[0].Terminal.TerminalId))
		require.Equal(t, acp.ToolCallStatusInProgress, shown(c).status)
	})

	t.Run("a quick command is over first", func(t *testing.T) {
		t.Parallel()
		c, s, h := connectHost(t)
		ended := start(t, h, "echo it")
		awaited(t, c)
		<-c.terminal("term-1").done
		require.Empty(t, c.updates("s"), "the client was told of a call it does not know")
		s.hear(call, result)
		<-ended
		eventually(t, func() bool { return shown(c).status == acp.ToolCallStatusCompleted }, "the call never ended")
		require.NotNil(t, shown(c).content[0].Terminal, "the terminal was not shown")
		require.Equal(t, []string{"term-1"}, c.released)
	})

	t.Run("the call never comes", func(t *testing.T) {
		t.Parallel()
		c, s, h := connectHost(t)
		<-start(t, h, "echo it")
		require.Empty(t, c.updates("s"), "the client was told of a call it does not know")
		require.Equal(t, []string{"term-1"}, c.released)
		// The client does not keep a terminal that was not shown.
		s.hear(call, result)
		eventually(t, func() bool { return shown(c).content != nil }, "the output was not shown")
		require.Nil(t, shown(c).content[0].Terminal)
		require.Equal(t, "what it printed", shown(c).content[0].Content.Content.Text.Text)
	})

	t.Run("a background job's call is over before its terminal is there", func(t *testing.T) {
		t.Parallel()
		c, s, h := connectHost(t)
		c.starting = make(chan struct{})
		start(t, h, "sleep 300")
		s.hear(call, result)
		eventually(t, func() bool { return shown(c).status == acp.ToolCallStatusCompleted }, "the call never ended")
		close(c.starting)
		awaited(t, c)
		require.Equal(t, "term-1", string(shown(c).content[0].Terminal.TerminalId))
		require.Equal(t, acp.ToolCallStatusCompleted, shown(c).status, "the call runs again")
	})
}
