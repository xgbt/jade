package biz

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

const (
	agentGraphNodePrepare          = "prepare"
	agentGraphNodeRouter           = "router"
	agentGraphNodeChitchat         = "chitchat"
	agentGraphNodePersonalData     = "personal_data"
	agentGraphNodeFitnessKnowledge = "fitness_knowledge"
	agentGraphNodeFinalize         = "finalize"
)

type agentRoute string

const (
	agentRouteChitchat         agentRoute = "chitchat"
	agentRoutePersonalData     agentRoute = "personal_data"
	agentRouteFitnessKnowledge agentRoute = "fitness_knowledge"
)

// agentRunState 是单次 Chat 图执行的内部状态，只在编排层节点间共享，Run 结束即丢弃。
type agentRunState struct {
	Input    AgentChatInput
	Messages []*schema.Message
	Route    agentRoute
}

// newCoachGraph 用三路状态图承载教练 Agent：prepare -> router -> 分支 -> finalize。
func newCoachGraph(chatModel model.BaseChatModel) (compose.Runnable[AgentChatInput, string], error) {
	runner, err := newCoachRunner(chatModel)
	if err != nil {
		return nil, err
	}
	return newAgentChatGraph(runner)
}

func newAgentChatGraph(runner *adk.Runner) (compose.Runnable[AgentChatInput, string], error) {
	graph := compose.NewGraph[AgentChatInput, string](
		compose.WithGenLocalState(func(context.Context) *agentRunState {
			return &agentRunState{}
		}),
	)

	nodes := []struct {
		key  string
		node *compose.Lambda
	}{
		{agentGraphNodePrepare, compose.InvokableLambda(prepareAgentChat)},
		{agentGraphNodeRouter, compose.InvokableLambda(routeAgentChat)},
		{agentGraphNodeChitchat, newChitchatNode(runner)},
		{agentGraphNodePersonalData, newPersonalDataNode(runner)},
		{agentGraphNodeFitnessKnowledge, newFitnessKnowledgeNode(runner)},
		{agentGraphNodeFinalize, newFinalizeNode()},
	}
	for _, item := range nodes {
		if err := graph.AddLambdaNode(item.key, item.node); err != nil {
			return nil, fmt.Errorf("add agent graph node %s: %w", item.key, err)
		}
	}

	if err := graph.AddEdge(compose.START, agentGraphNodePrepare); err != nil {
		return nil, fmt.Errorf("connect agent graph start to prepare: %w", err)
	}
	if err := graph.AddEdge(agentGraphNodePrepare, agentGraphNodeRouter); err != nil {
		return nil, fmt.Errorf("connect agent graph prepare to router: %w", err)
	}
	if err := graph.AddBranch(agentGraphNodeRouter, compose.NewGraphBranch(selectAgentBranch, map[string]bool{
		agentGraphNodeChitchat:         true,
		agentGraphNodePersonalData:     true,
		agentGraphNodeFitnessKnowledge: true,
	})); err != nil {
		return nil, fmt.Errorf("add agent graph intent branch: %w", err)
	}
	for _, nodeKey := range []string{
		agentGraphNodeChitchat,
		agentGraphNodePersonalData,
		agentGraphNodeFitnessKnowledge,
	} {
		if err := graph.AddEdge(nodeKey, agentGraphNodeFinalize); err != nil {
			return nil, fmt.Errorf("connect agent graph %s to finalize: %w", nodeKey, err)
		}
	}
	if err := graph.AddEdge(agentGraphNodeFinalize, compose.END); err != nil {
		return nil, fmt.Errorf("connect agent graph finalize to end: %w", err)
	}

	runnable, err := graph.Compile(context.Background())
	if err != nil {
		return nil, fmt.Errorf("compile agent chat graph: %w", err)
	}
	return runnable, nil
}

func newCoachRunner(chatModel model.BaseChatModel) (*adk.Runner, error) {
	agent, err := adk.NewChatModelAgent(context.Background(), &adk.ChatModelAgentConfig{
		Name:          "jade_fitness_coach",
		Description:   "Profile-aware fitness coach that reviews plans and workout logs.",
		Instruction:   coachInstruction,
		Model:         chatModel,
		MaxIterations: 6,
	})
	if err != nil {
		return nil, fmt.Errorf("create Eino ChatModelAgent: %w", err)
	}
	return adk.NewRunner(context.Background(), adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: true,
	}), nil
}

func prepareAgentChat(ctx context.Context, input AgentChatInput) (AgentChatInput, error) {
	messages := buildChatMessages(input)
	if err := compose.ProcessState[*agentRunState](ctx, func(_ context.Context, state *agentRunState) error {
		state.Input = input
		state.Messages = messages
		return nil
	}); err != nil {
		return AgentChatInput{}, fmt.Errorf("write agent run state: %w", err)
	}
	return input, nil
}

func routeAgentChat(ctx context.Context, input AgentChatInput) (AgentChatInput, error) {
	route := classifyAgentRoute(input.UserContent)
	if err := compose.ProcessState[*agentRunState](ctx, func(_ context.Context, state *agentRunState) error {
		state.Route = route
		return nil
	}); err != nil {
		return AgentChatInput{}, fmt.Errorf("write agent route: %w", err)
	}
	return input, nil
}

func selectAgentBranch(ctx context.Context, _ AgentChatInput) (string, error) {
	var route agentRoute
	if err := compose.ProcessState[*agentRunState](ctx, func(_ context.Context, state *agentRunState) error {
		route = state.Route
		return nil
	}); err != nil {
		return "", fmt.Errorf("read agent route: %w", err)
	}
	switch route {
	case agentRouteChitchat:
		return agentGraphNodeChitchat, nil
	case agentRoutePersonalData:
		return agentGraphNodePersonalData, nil
	case agentRouteFitnessKnowledge:
		return agentGraphNodeFitnessKnowledge, nil
	default:
		// 低置信度默认走知识分支，后续接入 RAG 后由检索与引用校验兜底。
		return agentGraphNodeFitnessKnowledge, nil
	}
}

// classifyAgentRoute 是路由骨架的确定性实现；后续可替换为模型路由，同时保留低置信度回退知识分支。
func classifyAgentRoute(content string) agentRoute {
	text := strings.ToLower(strings.TrimSpace(content))
	if text == "" {
		return agentRouteChitchat
	}
	if containsAnyKeyword(text, []string{
		"我的", "档案", "计划", "训练记录", "最近", "体重", "身高", "目标",
		"深蹲", "卧推", "硬拉", "重量", "组数", "次数", "rpe", "热量", "蛋白质",
	}) {
		return agentRoutePersonalData
	}
	if containsAnyKeyword(text, []string{
		"怎么", "如何", "为什么", "动作", "热身", "拉伸", "受伤", "疼", "痛",
		"膝", "腰", "肩", "增肌", "减脂", "有氧", "力量", "训练",
	}) {
		return agentRouteFitnessKnowledge
	}
	return agentRouteChitchat
}

func containsAnyKeyword(text string, keywords []string) bool {
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			return true
		}
	}
	return false
}

// 三个分支当前复用同一教练 Runner 作为占位实现，后续替换为各自的编排逻辑。
func newChitchatNode(runner *adk.Runner) *compose.Lambda {
	return newCoachNode(runner)
}

func newPersonalDataNode(runner *adk.Runner) *compose.Lambda {
	return newCoachNode(runner)
}

func newFitnessKnowledgeNode(runner *adk.Runner) *compose.Lambda {
	return newCoachNode(runner)
}

func newCoachNode(runner *adk.Runner) *compose.Lambda {
	return compose.StreamableLambda(func(ctx context.Context, _ AgentChatInput) (*schema.StreamReader[string], error) {
		var (
			input    AgentChatInput
			messages []*schema.Message
		)
		// 只在锁内复制状态，避免耗时推理期间持有状态锁。
		if err := compose.ProcessState[*agentRunState](ctx, func(_ context.Context, state *agentRunState) error {
			input = state.Input
			messages = append([]*schema.Message(nil), state.Messages...)
			return nil
		}); err != nil {
			return nil, fmt.Errorf("read agent run state: %w", err)
		}
		return streamCoachReply(ctx, runner, input, messages), nil
	})
}

// newFinalizeNode 预留引用校验与输出统一收口位置；骨架阶段先透传流式文本。
func newFinalizeNode() *compose.Lambda {
	return compose.TransformableLambda(func(_ context.Context, input *schema.StreamReader[string]) (*schema.StreamReader[string], error) {
		return input, nil
	})
}

// buildChatMessages 将历史消息转换为模型消息；历史末尾没有当前用户输入时补上，避免调用方只传历史时丢问题。
func buildChatMessages(input AgentChatInput) []*schema.Message {
	messages := make([]*schema.Message, 0, len(input.History)+1)
	for _, message := range input.History {
		if message == nil {
			continue
		}
		switch message.Role {
		case ChatRoleUser:
			messages = append(messages, schema.UserMessage(message.Content))
		case ChatRoleAssistant:
			messages = append(messages, schema.AssistantMessage(message.Content, nil))
		}
	}
	last := len(messages) - 1
	if last < 0 || messages[last].Role != schema.User || messages[last].Content != input.UserContent {
		messages = append(messages, schema.UserMessage(input.UserContent))
	}
	return messages
}

func streamCoachReply(
	ctx context.Context,
	runner *adk.Runner,
	input AgentChatInput,
	messages []*schema.Message,
) *schema.StreamReader[string] {
	reader, writer := schema.Pipe[string](0)
	go func() {
		defer writer.Close()

		iterator := runner.Run(ctx, messages, adk.WithSessionValues(map[string]any{
			"Profile": formatProfileForPrompt(input.Profile),
			"Plan":    formatPlanForPrompt(input.ActivePlan),
			"Logs":    formatLogsForPrompt(input.RecentLogs),
		}))
		for {
			event, ok := iterator.Next()
			if !ok {
				return
			}
			if event.Err != nil {
				writer.Send("", event.Err)
				return
			}
			if event.Output == nil || event.Output.MessageOutput == nil {
				continue
			}
			output := event.Output.MessageOutput
			if output.IsStreaming && output.MessageStream != nil {
				if forwardCoachMessageStream(output.MessageStream, writer) {
					return
				}
				continue
			}
			if output.Message != nil && output.Message.Content != "" {
				if writer.Send(output.Message.Content, nil) {
					return
				}
			}
		}
	}()
	return reader
}

func forwardCoachMessageStream(
	stream *schema.StreamReader[*schema.Message],
	writer *schema.StreamWriter[string],
) bool {
	defer stream.Close()
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			return false
		}
		if err != nil {
			writer.Send("", err)
			return true
		}
		if chunk == nil || chunk.Content == "" {
			continue
		}
		if writer.Send(chunk.Content, nil) {
			return true
		}
	}
}
