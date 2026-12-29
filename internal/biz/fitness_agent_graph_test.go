package biz

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

type barrierEchoChatModel struct {
	entered chan struct{}
	release chan struct{}
}

func newBarrierEchoChatModel() *barrierEchoChatModel {
	return &barrierEchoChatModel{
		entered: make(chan struct{}, 8),
		release: make(chan struct{}),
	}
}

func (m *barrierEchoChatModel) wait() {
	m.entered <- struct{}{}
	<-m.release
}

func (m *barrierEchoChatModel) reply(input []*schema.Message) string {
	var system, user string
	for _, message := range input {
		if message == nil {
			continue
		}
		switch message.Role {
		case schema.System:
			system = message.Content
		case schema.User:
			user = message.Content
		}
	}
	return system + "\n|USER|" + user
}

func (m *barrierEchoChatModel) Generate(
	_ context.Context,
	input []*schema.Message,
	_ ...model.Option,
) (*schema.Message, error) {
	m.wait()
	return schema.AssistantMessage(m.reply(input), nil), nil
}

func (m *barrierEchoChatModel) Stream(
	_ context.Context,
	input []*schema.Message,
	_ ...model.Option,
) (*schema.StreamReader[*schema.Message], error) {
	m.wait()
	return schema.StreamReaderFromArray([]*schema.Message{
		schema.AssistantMessage(m.reply(input), nil),
	}), nil
}

func TestChatGraphIsolatesStateAcrossConcurrentRuns(t *testing.T) {
	chatModel := newBarrierEchoChatModel()
	chatGraph, err := newCoachGraph(chatModel)
	if err != nil {
		t.Fatalf("newCoachGraph() error = %v", err)
	}
	agent := &einoFitnessAgent{chatGraph: chatGraph}

	type runResult struct {
		goal     string
		reply    string
		streamed string
		err      error
	}
	run := func(goal, userContent string) runResult {
		var streamed strings.Builder
		reply, err := agent.Chat(context.Background(), AgentChatInput{
			AgentContext: AgentContext{
				Profile: &UserProfile{Goal: goal, Equipment: "哑铃", DaysPerWeek: 3},
			},
			History: []*ChatMessage{
				{Role: ChatRoleAssistant, Content: "上一轮回复"},
			},
			UserContent: userContent,
		}, func(delta string) error {
			streamed.WriteString(delta)
			return nil
		})
		return runResult{goal: goal, reply: reply, streamed: streamed.String(), err: err}
	}

	results := make(chan runResult, 2)
	go func() { results <- run("增肌目标A", "问题A") }()
	go func() { results <- run("减脂目标B", "问题B") }()

	released := false
	defer func() {
		if !released {
			close(chatModel.release)
		}
	}()
	for i := 0; i < 2; i++ {
		select {
		case <-chatModel.entered:
		case <-time.After(3 * time.Second):
			t.Fatalf("并发 Run 未同时进入模型调用，已进入 %d 次", i)
		}
	}
	close(chatModel.release)
	released = true

	for i := 0; i < 2; i++ {
		result := <-results
		if result.err != nil {
			t.Fatalf("Chat(%s) error = %v", result.goal, result.err)
		}
		if result.reply == "" || result.streamed != result.reply {
			t.Fatalf("Chat(%s) reply=%q streamed=%q, want equal non-empty", result.goal, result.reply, result.streamed)
		}
		if !strings.Contains(result.reply, result.goal) {
			t.Fatalf("Chat(%s) reply = %q, want own profile goal injected", result.goal, result.reply)
		}
		if !strings.Contains(result.reply, "|USER|问题") {
			t.Fatalf("Chat(%s) reply = %q, want current user content appended after history", result.goal, result.reply)
		}
		otherGoal := "减脂目标B"
		if result.goal == otherGoal {
			otherGoal = "增肌目标A"
		}
		if strings.Contains(result.reply, otherGoal) {
			t.Fatalf("Chat(%s) reply = %q, leaked another run state %q", result.goal, result.reply, otherGoal)
		}
	}
}

func TestBuildChatMessagesAppendsMissingCurrentUserContent(t *testing.T) {
	messages := buildChatMessages(AgentChatInput{
		History: []*ChatMessage{
			nil,
			{Role: ChatRoleAssistant, Content: "上一轮回复"},
		},
		UserContent: "这一轮问题",
	})
	if len(messages) != 2 {
		t.Fatalf("buildChatMessages() len = %d, want 2", len(messages))
	}
	if messages[1].Role != schema.User || messages[1].Content != "这一轮问题" {
		t.Fatalf("last message = %+v, want current user content", messages[1])
	}
}

func TestBuildChatMessagesDoesNotDuplicateCurrentUserContent(t *testing.T) {
	messages := buildChatMessages(AgentChatInput{
		History: []*ChatMessage{
			{Role: ChatRoleUser, Content: "这一轮问题"},
		},
		UserContent: "这一轮问题",
	})
	if len(messages) != 1 {
		t.Fatalf("buildChatMessages() len = %d, want 1", len(messages))
	}
	if messages[0].Role != schema.User || messages[0].Content != "这一轮问题" {
		t.Fatalf("message = %+v, want single current user content", messages[0])
	}
}

func TestClassifyAgentRoute(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    agentRoute
	}{
		{name: "empty", content: "", want: agentRouteChitchat},
		{name: "greeting", content: "你好呀", want: agentRouteChitchat},
		{name: "personal logs", content: "我最近的训练记录怎么样", want: agentRoutePersonalData},
		{name: "personal rpe", content: "RPE 9 正常吗", want: agentRoutePersonalData},
		{name: "knowledge injury", content: "膝盖疼怎么拉伸", want: agentRouteFitnessKnowledge},
		{name: "knowledge training", content: "怎么安排增肌训练", want: agentRouteFitnessKnowledge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyAgentRoute(tc.content); got != tc.want {
				t.Fatalf("classifyAgentRoute(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}

func TestRouteAgentChatSelectsExpectedBranch(t *testing.T) {
	branchNodes := map[string]bool{
		agentGraphNodeChitchat:         true,
		agentGraphNodePersonalData:     true,
		agentGraphNodeFitnessKnowledge: true,
	}
	cases := []struct {
		content string
		want    agentRoute
	}{
		{content: "你好", want: agentRouteChitchat},
		{content: "我最近的训练记录怎么样", want: agentRoutePersonalData},
		{content: "膝盖疼怎么拉伸", want: agentRouteFitnessKnowledge},
	}

	for _, tc := range cases {
		t.Run(string(tc.want), func(t *testing.T) {
			graph := compose.NewGraph[AgentChatInput, string](
				compose.WithGenLocalState(func(context.Context) *agentRunState {
					return &agentRunState{}
				}),
			)
			if err := graph.AddLambdaNode(agentGraphNodeRouter, compose.InvokableLambda(routeAgentChat)); err != nil {
				t.Fatalf("AddLambdaNode(router) error = %v", err)
			}
			for nodeKey := range branchNodes {
				nodeKey := nodeKey
				node := compose.InvokableLambda(func(ctx context.Context, _ AgentChatInput) (string, error) {
					if nodeKey != string(tc.want) {
						return "", fmt.Errorf("unexpected branch %s", nodeKey)
					}
					var route agentRoute
					if err := compose.ProcessState[*agentRunState](ctx, func(_ context.Context, state *agentRunState) error {
						route = state.Route
						return nil
					}); err != nil {
						return "", err
					}
					return string(route), nil
				})
				if err := graph.AddLambdaNode(nodeKey, node); err != nil {
					t.Fatalf("AddLambdaNode(%s) error = %v", nodeKey, err)
				}
				if err := graph.AddEdge(nodeKey, compose.END); err != nil {
					t.Fatalf("AddEdge(%s, END) error = %v", nodeKey, err)
				}
			}
			if err := graph.AddBranch(agentGraphNodeRouter, compose.NewGraphBranch(selectAgentBranch, branchNodes)); err != nil {
				t.Fatalf("AddBranch() error = %v", err)
			}
			if err := graph.AddEdge(compose.START, agentGraphNodeRouter); err != nil {
				t.Fatalf("AddEdge(START, router) error = %v", err)
			}

			runnable, err := graph.Compile(context.Background())
			if err != nil {
				t.Fatalf("Compile() error = %v", err)
			}
			got, err := runnable.Invoke(context.Background(), AgentChatInput{UserContent: tc.content})
			if err != nil {
				t.Fatalf("Invoke() error = %v", err)
			}
			if got != string(tc.want) {
				t.Fatalf("Invoke() = %q, want route %q", got, tc.want)
			}
		})
	}
}
