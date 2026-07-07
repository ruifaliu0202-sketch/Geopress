import type { AgentChatMessage } from '../../../../components/agent/AgentOverlay';
import type {
  AgentMessage,
  AgentSession,
  AgentSessionResponse,
  CampaignAccountReadinessStatus,
  CampaignAccountResourceCandidate,
  CampaignAccountResourceWorkflowResponse,
  CampaignContentGenerationWorkflowResponse,
  CampaignContentMaterializationWorkflowResponse,
  CampaignContentPlan,
  CampaignContentPlanWorkflowResponse,
  CampaignGoalBrief,
  CampaignGoalBriefWorkflowResponse,
  CampaignKnowledgeCandidate,
  CampaignKnowledgeContextWorkflowResponse,
  CampaignPublishMaterializationWorkflowResponse,
  CampaignPublishPlanWorkflowResponse,
  CampaignWorkflow,
  CampaignWorkflowAction,
  CampaignWorkflowArtifact,
  CampaignWorkflowNode,
} from '../../../../types';

export type CampaignAgentBriefFormState = {
  objective: string;
  targetAudiences: string;
  products: string;
  period: string;
  successMetrics: string;
};

export const campaignAgentTypingMessageId = 'campaign-agent-typing';
export const campaignAgentRevealDelayMs = 260;
export const campaignAgentStructuredActions = {
  briefGenerated: 'brief_generated',
  briefRegenerate: 'brief_regenerate',
  knowledgeContextGenerated: 'knowledge_context_generated',
  accountResourceGenerated: 'account_resource_generated',
  contentPlanGenerated: 'content_plan_generated',
  contentMaterialized: 'content_materialized',
  contentGenerationGenerated: 'content_generation_generated',
  publishPlanGenerated: 'publish_plan_generated',
  publishPlanConfirm: 'publish_plan_confirm',
} as const;

export function emptyCampaignAgentBriefForm(): CampaignAgentBriefFormState {
  return {
    objective: '',
    targetAudiences: '',
    products: '',
    period: '',
    successMetrics: '',
  };
}

export function campaignBriefToForm(brief?: CampaignGoalBrief | null): CampaignAgentBriefFormState {
  return {
    objective: brief?.objective ?? '',
    targetAudiences: (brief?.targetAudiences ?? []).join('\n'),
    products: (brief?.products ?? []).join('\n'),
    period: brief?.period ?? '',
    successMetrics: (brief?.successMetrics ?? []).join('\n'),
  };
}

export function campaignBriefFormToPayload(form: CampaignAgentBriefFormState): CampaignGoalBrief {
  return {
    objective: form.objective.trim(),
    targetAudiences: linesValue(form.targetAudiences),
    products: linesValue(form.products),
    period: form.period.trim(),
    successMetrics: linesValue(form.successMetrics),
  };
}

function linesValue(value: string): string[] {
  return value
    .split(/\n|,|，/)
    .map((item) => item.trim())
    .filter(Boolean);
}

export function agentStatusLabel(session: AgentSession | null, loading: boolean, response: CampaignGoalBriefWorkflowResponse | null) {
  if (loading) {
    return '执行中';
  }
  if (session?.status === 'canceled' || response?.workflow.status === 'canceled') {
    return '已终止';
  }
  if (session?.currentNodeKey === 'content_materialization' || response?.workflow.currentNodeKey === 'content_materialization') {
    return response?.workflow.status === 'completed' || session?.status === 'completed' ? '已创建内容任务' : '等待创建内容任务';
  }
  if (session?.currentNodeKey === 'content_generation' || response?.workflow.currentNodeKey === 'content_generation') {
    return '等待正文生成';
  }
  if (session?.currentNodeKey === 'publish_plan' || response?.workflow.currentNodeKey === 'publish_plan') {
    return session?.status === 'completed' || response?.workflow.status === 'completed' ? '已创建发布任务' : '等待发布计划';
  }
  if (session?.status === 'completed' || response?.workflow.status === 'completed') {
    return '已完成';
  }
  if (session?.currentNodeKey === 'content_plan' || response?.workflow.currentNodeKey === 'content_plan') {
    return '等待内容规划';
  }
  if (session?.currentNodeKey === 'knowledge_context_selection' || response?.workflow.currentNodeKey === 'knowledge_context_selection') {
    return '等待知识库扫描';
  }
  if (session?.currentNodeKey === 'account_resource_selection' || response?.workflow.currentNodeKey === 'account_resource_selection') {
    return '等待账号扫描';
  }
  if (session?.currentNodeKey === 'goal_brief' || response) {
    return '等待确认';
  }
  return '等待目标';
}

export function agentSubtitle(session: AgentSession | null, response: CampaignGoalBriefWorkflowResponse | null) {
  if (session?.status === 'canceled' || response?.workflow.status === 'canceled') {
    return '当前战役创建流程已终止。';
  }
  if (session?.currentNodeKey === 'content_materialization' || response?.workflow.currentNodeKey === 'content_materialization') {
    return response?.workflow.status === 'completed' || session?.status === 'completed'
      ? '内容任务已创建，可以继续生成正文草稿。'
      : '内容规划已确认，当前节点只把规划落地为战役选题和内容任务。';
  }
  if (session?.currentNodeKey === 'content_generation' || response?.workflow.currentNodeKey === 'content_generation') {
    return '内容任务已创建，当前节点生成正文草稿并等待确认绑定到任务。';
  }
  if (session?.currentNodeKey === 'publish_plan' || response?.workflow.currentNodeKey === 'publish_plan') {
    return session?.status === 'completed' || response?.workflow.status === 'completed'
      ? '发布计划已确认，系统已创建定时任务和待发布 Job。'
      : '正文草稿已确认，当前节点生成账号和时间组成的发布计划。';
  }
  if (session?.status === 'completed' || response?.workflow.status === 'completed') {
    return '发布计划已确认，系统已创建定时任务和待发布 Job。';
  }
  if (session?.currentNodeKey === 'content_plan' || response?.workflow.currentNodeKey === 'content_plan') {
    return '账号资源已确认，当前节点只生成和确认内容规划，不生成正文。';
  }
  if (session?.currentNodeKey === 'knowledge_context_selection' || response?.workflow.currentNodeKey === 'knowledge_context_selection') {
    return '目标 Brief 已确认，当前节点只允许扫描工作区知识库上下文。';
  }
  if (session?.currentNodeKey === 'account_resource_selection' || response?.workflow.currentNodeKey === 'account_resource_selection') {
    return '知识上下文已确认，当前节点只允许扫描和确认工作区账号资源。';
  }
  if (session?.currentNodeKey === 'goal_brief' || response) {
    return '当前节点只允许编辑 Brief、重新生成、确认或丢弃。';
  }
  return '当前节点只接收战役目标，渠道和账号会在后续节点选择。';
}

export function agentMessageToChatMessage(message: AgentMessage): AgentChatMessage {
  return {
    id: message.id,
    actor: agentMessageActor(message.actorType),
    text: message.contentText || (message.actorType === 'user' ? '已提交动作' : '已更新流程状态'),
    meta: message.actionType || message.messageType,
    actionType: message.actionType,
    messageType: message.messageType,
    workflowId: message.workflowId,
    nodeId: message.nodeId,
    createdAt: message.createdAt,
    payload: message.content ?? {},
  };
}

function agentMessageActor(actorType: AgentMessage['actorType']): AgentChatMessage['actor'] {
  if (actorType === 'user') {
    return 'user';
  }
  if (actorType === 'system' || actorType === 'tool') {
    return 'system';
  }
  return 'ai';
}

export function hasAgentAction(session: AgentSession | null, action: string) {
  return Boolean(session?.allowedActions.includes(action));
}

export function campaignKnowledgeCandidateName(candidates: CampaignKnowledgeCandidate[], knowledgeBaseId: string) {
  const candidate = candidates.find((item) => item.knowledgeBaseId === knowledgeBaseId);
  return candidate?.knowledgeBaseName || knowledgeBaseId;
}

export function campaignKnowledgeRetrievalModeLabel(mode?: string) {
  switch (mode) {
    case 'vector':
      return '向量';
    case 'keyword':
      return '关键词';
    case 'hybrid':
      return '混合';
    case 'metadata_only':
      return '仅元数据';
    default:
      return '未知';
  }
}

export function campaignKnowledgeScoreText(value?: number) {
  if (typeof value !== 'number' || Number.isNaN(value)) {
    return '0';
  }
  return value % 1 === 0 ? String(value) : value.toFixed(2);
}

export function defaultCampaignKnowledgeScanAssessment(): CampaignKnowledgeContextWorkflowResponse['scanAssessment'] {
  return {
    status: 'insufficient_facts',
    confidence: 0,
    recommendedAction: 'continue_with_warning',
    reasons: [],
    blocking: false,
  };
}

export function campaignKnowledgeAssessmentLabel(status: CampaignKnowledgeContextWorkflowResponse['scanAssessment']['status']) {
  switch (status) {
    case 'ready':
      return '可继续';
    case 'needs_more_facts':
      return '建议补充事实';
    default:
      return '事实不足';
  }
}

export function campaignKnowledgeAssessmentSeverity(status: CampaignKnowledgeContextWorkflowResponse['scanAssessment']['status']): 'success' | 'warning' | 'error' {
  if (status === 'ready') {
    return 'success';
  }
  if (status === 'needs_more_facts') {
    return 'warning';
  }
  return 'error';
}

export function campaignKnowledgeContinueButtonLabel(status?: CampaignKnowledgeContextWorkflowResponse['scanAssessment']['status']) {
  switch (status) {
    case 'ready':
      return '继续';
    case 'needs_more_facts':
      return '继续但建议补充事实';
    default:
      return '继续但标记事实不足';
  }
}

export function campaignKnowledgeScanLabel(hasExistingScan: boolean) {
  return hasExistingScan ? '重新检索并评估分数' : '扫描知识库并评估分数';
}

export function defaultCampaignAccountReadiness(): CampaignAccountResourceWorkflowResponse['readiness'] {
  return {
    status: 'blocked',
    confidence: 0,
    recommendedAction: 'connect_account',
    reasons: [],
    blocking: true,
  };
}

export function campaignAccountReadinessLabel(status: CampaignAccountReadinessStatus) {
  switch (status) {
    case 'ready':
      return '可继续';
    case 'needs_setup':
      return '建议确认账号';
    default:
      return '账号不足';
  }
}

export function campaignAccountReadinessSeverity(status: CampaignAccountReadinessStatus): 'success' | 'warning' | 'error' {
  if (status === 'ready') {
    return 'success';
  }
  if (status === 'needs_setup') {
    return 'warning';
  }
  return 'error';
}

export function campaignAccountContinueButtonLabel(status?: CampaignAccountReadinessStatus) {
  switch (status) {
    case 'ready':
      return '继续';
    case 'needs_setup':
      return '继续但建议确认账号';
    default:
      return '继续但账号资源不足';
  }
}

export function campaignAccountScanLabel(hasExistingScan: boolean) {
  return hasExistingScan ? '重新扫描账号资源' : '扫描账号资源';
}

export function campaignAccountScoreText(value?: number) {
  if (typeof value !== 'number' || Number.isNaN(value)) {
    return '0';
  }
  return `${Math.round(value * 100)}%`;
}

export function campaignContentPlanButtonLabel(hasPlan: boolean) {
  return hasPlan ? '重新生成内容规划' : '生成内容规划';
}

export function campaignContentPlanContinueButtonLabel() {
  return '确认内容规划';
}

export function campaignContentMaterializationButtonLabel() {
  return '创建内容任务';
}

export function campaignContentGenerationButtonLabel(hasContentGeneration: boolean) {
  return hasContentGeneration ? '重新生成正文草稿' : '生成正文草稿';
}

export function campaignContentGenerationConfirmButtonLabel() {
  return '确认正文草稿';
}

export function campaignPublishPlanButtonLabel(hasPublishPlan: boolean) {
  return hasPublishPlan ? '重新生成发布计划' : '生成发布计划';
}

export function campaignPublishPlanConfirmButtonLabel() {
  return '确认发布计划';
}

export function mergeAgentChatMessages(current: AgentChatMessage[], incoming: AgentChatMessage[]) {
  const byId = new Map(current.map((item) => [item.id, item]));
  incoming.forEach((message) => byId.set(message.id, message));
  return Array.from(byId.values()).filter((message) => message.id !== campaignAgentTypingMessageId || message.typing);
}

export function campaignAgentMessageAction(message: AgentChatMessage) {
  return message.actionType || message.meta || '';
}

export function campaignAgentMessageHasAction(message: AgentChatMessage, ...actions: string[]) {
  const action = campaignAgentMessageAction(message);
  return actions.includes(action);
}

export function hasCampaignAgentMessageAction(messages: AgentChatMessage[], ...actions: string[]) {
  return messages.some((message) => campaignAgentMessageHasAction(message, ...actions));
}

export function wait(ms: number) {
  return new Promise((resolve) => {
    window.setTimeout(resolve, ms);
  });
}

function resumedWorkflowAction(workflow: CampaignWorkflow, node: CampaignWorkflowNode, output: Record<string, unknown>): CampaignWorkflowAction {
  return {
    id: '',
    workspaceId: workflow.workspaceId,
    workflowId: workflow.id,
    nodeId: node.id,
    actorType: 'system',
    actorUserId: '',
    actionType: 'session_resume',
    input: {},
    output,
    targetType: '',
    targetId: '',
    generationRequestId: '',
    createdAt: node.updatedAt,
  };
}

function resumedWorkflowArtifact(
  workflow: CampaignWorkflow,
  node: CampaignWorkflowNode,
  artifactType: string,
  status: CampaignWorkflowArtifact['status'],
  content: Record<string, unknown>,
): CampaignWorkflowArtifact {
  return {
    id: '',
    workspaceId: workflow.workspaceId,
    workflowId: workflow.id,
    nodeId: node.id,
    artifactType,
    version: 0,
    status,
    content,
    sourceActionId: '',
    generationRequestId: '',
    createdByType: 'system',
    createdByUserId: '',
    createdAt: node.updatedAt,
  };
}

export function campaignGoalBriefResponseFromAgentSession(response: AgentSessionResponse): CampaignGoalBriefWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  if (!workflow) {
    return null;
  }
  const briefCompleted =
    workflow.currentNodeKey === 'knowledge_context_selection' ||
    workflow.currentNodeKey === 'account_resource_selection' ||
    workflow.currentNodeKey === 'content_plan' ||
    workflow.currentNodeKey === 'content_materialization' ||
    workflow.currentNodeKey === 'content_generation' ||
    workflow.currentNodeKey === 'publish_plan' ||
    workflow.status === 'completed';
  const nodeStatus: CampaignGoalBriefWorkflowResponse['node']['status'] =
    briefCompleted ? 'completed' : workflow.status === 'canceled' ? 'canceled' : 'waiting_user';
  const artifactStatus: CampaignGoalBriefWorkflowResponse['artifact']['status'] = briefCompleted ? 'accepted' : 'active';
  const node = response.currentNode ?? {
    id: '',
    workspaceId: workflow.workspaceId,
    workflowId: workflow.id,
    nodeKey: briefCompleted ? 'goal_brief' : workflow.currentNodeKey,
    nodeType: 'agent_resumed',
    title: '目标理解',
    status: nodeStatus,
    input: {},
    output: {},
    errorMessage: '',
    requiresUserAction: workflow.status === 'waiting_user',
    createdAt: workflow.createdAt,
    updatedAt: workflow.updatedAt,
  };
  return {
    workflow,
    node,
    action: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      actorType: 'system',
      actorUserId: '',
      actionType: 'session_resume',
      input: {},
      output: {},
      targetType: '',
      targetId: '',
      generationRequestId: '',
      createdAt: workflow.updatedAt,
    },
    artifact: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      artifactType: 'campaign_goal_brief',
      version: 0,
      status: artifactStatus,
      content: { brief: workflow.brief },
      sourceActionId: '',
      generationRequestId: '',
      createdByType: 'system',
      createdByUserId: '',
      createdAt: workflow.updatedAt,
    },
    warnings: [],
    issues: [],
    generated: true,
    validated: briefCompleted,
  };
}

export function campaignKnowledgeContextResponseFromAgentSession(response: AgentSessionResponse): CampaignKnowledgeContextWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  const node = response.currentNode;
  if (!workflow || !node || node.nodeKey !== 'knowledge_context_selection') {
    return null;
  }
  const output = node.output ?? {};
  const plan = (typeof output.plan === 'object' && output.plan ? output.plan : {}) as CampaignKnowledgeContextWorkflowResponse['plan'];
  return {
    workflow,
    node,
    action: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      actorType: 'system',
      actorUserId: '',
      actionType: 'session_resume',
      input: {},
      output,
      targetType: '',
      targetId: '',
      generationRequestId: '',
      createdAt: node.updatedAt,
    },
    artifact: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      artifactType: 'campaign_knowledge_context',
      version: 0,
      status: 'active',
      content: output,
      sourceActionId: '',
      generationRequestId: '',
      createdByType: 'system',
      createdByUserId: '',
      createdAt: node.updatedAt,
    },
    plan: {
      intent: plan.intent ?? '',
      semanticQueries: Array.isArray(plan.semanticQueries) ? plan.semanticQueries : [],
      keywordQueries: Array.isArray(plan.keywordQueries) ? plan.keywordQueries : [],
    },
    candidates: Array.isArray(output.candidates) ? (output.candidates as CampaignKnowledgeCandidate[]) : [],
    scanAssessment: campaignKnowledgeScanAssessmentFromUnknown(output.scanAssessment),
    recommendations: Array.isArray(output.recommendations)
      ? (output.recommendations as CampaignKnowledgeContextWorkflowResponse['recommendations'])
      : [],
    recommendedKnowledgeBaseIds: Array.isArray(output.recommendedKnowledgeBaseIds)
      ? (output.recommendedKnowledgeBaseIds as string[])
      : [],
    summary: typeof output.summary === 'string' ? output.summary : '',
    warnings: Array.isArray(output.warnings) ? (output.warnings as string[]) : [],
  };
}

export function campaignAccountResourceResponseFromAgentSession(response: AgentSessionResponse): CampaignAccountResourceWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  const node = response.currentNode;
  if (!workflow || !node || node.nodeKey !== 'account_resource_selection') {
    return null;
  }
  const output = node.output ?? {};
  return {
    workflow,
    node,
    action: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      actorType: 'system',
      actorUserId: '',
      actionType: 'session_resume',
      input: {},
      output,
      targetType: '',
      targetId: '',
      generationRequestId: '',
      createdAt: node.updatedAt,
    },
    artifact: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      artifactType: 'campaign_account_resource',
      version: 0,
      status: 'active',
      content: output,
      sourceActionId: '',
      generationRequestId: '',
      createdByType: 'system',
      createdByUserId: '',
      createdAt: node.updatedAt,
    },
    availableAccounts: campaignAccountCandidatesFromUnknown(output.availableAccounts),
    recommendedAccountIds: Array.isArray(output.recommendedAccountIds)
      ? output.recommendedAccountIds.filter((item): item is string => typeof item === 'string')
      : [],
    blockedAccounts: campaignAccountCandidatesFromUnknown(output.blockedAccounts),
    readiness: campaignAccountReadinessFromUnknown(output.readiness),
    summary: typeof output.summary === 'string' ? output.summary : '',
    warnings: Array.isArray(output.warnings) ? (output.warnings as string[]) : [],
  };
}

export function campaignContentPlanResponseFromAgentSession(response: AgentSessionResponse): CampaignContentPlanWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  const node = response.currentNode;
  if (!workflow || !node || (node.nodeKey !== 'content_plan' && node.nodeKey !== 'content_materialization')) {
    return null;
  }
  const output = node.nodeKey === 'content_materialization' ? {} : node.output ?? {};
  const plan = campaignContentPlanFromUnknown(output.plan);
  if (!plan) {
    return null;
  }
  return {
    workflow,
    node,
    action: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      actorType: 'system',
      actorUserId: '',
      actionType: 'session_resume',
      input: {},
      output,
      targetType: '',
      targetId: '',
      generationRequestId: '',
      createdAt: node.updatedAt,
    },
    artifact: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      artifactType: 'campaign_content_plan',
      version: 0,
      status: node.status === 'completed' ? 'accepted' : 'active',
      content: output,
      sourceActionId: '',
      generationRequestId: '',
      createdByType: 'system',
      createdByUserId: '',
      createdAt: node.updatedAt,
    },
    plan,
    summary: typeof output.summary === 'string' ? output.summary : plan.strategySummary,
    warnings: Array.isArray(output.warnings) ? (output.warnings as string[]) : [],
  };
}

export function campaignContentMaterializationResponseFromAgentSession(response: AgentSessionResponse): CampaignContentMaterializationWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  const node = response.currentNode;
  if (!workflow || !node || node.nodeKey !== 'content_materialization') {
    return null;
  }
  const output = node.output ?? {};
  const result = output.result;
  const campaign = output.campaign;
  if (!result || typeof result !== 'object' || !campaign || typeof campaign !== 'object') {
    return null;
  }
  return {
    workflow,
    node,
    action: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      actorType: 'system',
      actorUserId: '',
      actionType: 'session_resume',
      input: {},
      output,
      targetType: '',
      targetId: '',
      generationRequestId: '',
      createdAt: node.updatedAt,
    },
    artifact: {
      id: '',
      workspaceId: workflow.workspaceId,
      workflowId: workflow.id,
      nodeId: node.id,
      artifactType: 'campaign_content_materialization',
      version: 0,
      status: node.status === 'completed' ? 'accepted' : 'active',
      content: output,
      sourceActionId: '',
      generationRequestId: '',
      createdByType: 'system',
      createdByUserId: '',
      createdAt: node.updatedAt,
    },
    campaign: campaign as CampaignContentMaterializationWorkflowResponse['campaign'],
    result: result as CampaignContentMaterializationWorkflowResponse['result'],
    summary: typeof output.summary === 'string' ? output.summary : '',
    warnings: Array.isArray(output.warnings) ? (output.warnings as string[]) : [],
  };
}

export function campaignContentGenerationResponseFromAgentSession(response: AgentSessionResponse): CampaignContentGenerationWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  const node = response.currentNode;
  if (!workflow || !node || node.nodeKey !== 'content_generation') {
    return null;
  }
  const output = node.output ?? {};
  const generatedItems = Array.isArray(output.generatedItems)
    ? (output.generatedItems as CampaignContentGenerationWorkflowResponse['generatedItems'])
    : [];
  if (generatedItems.length === 0) {
    return null;
  }
  return {
    workflow,
    node,
    action: resumedWorkflowAction(workflow, node, output),
    artifact: resumedWorkflowArtifact(workflow, node, 'campaign_content_generation', node.status === 'completed' ? 'accepted' : 'active', output),
    generatedItems,
    calendarItemCount: typeof output.calendarItemCount === 'number' ? output.calendarItemCount : generatedItems.length,
    summary: typeof output.summary === 'string' ? output.summary : '',
    warnings: Array.isArray(output.warnings) ? (output.warnings as string[]) : [],
  };
}

export function campaignPublishPlanResponseFromAgentSession(response: AgentSessionResponse): CampaignPublishPlanWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  const node = response.currentNode;
  if (!workflow || !node || node.nodeKey !== 'publish_plan') {
    return null;
  }
  const output = node.output ?? {};
  const planItems = Array.isArray(output.planItems)
    ? (output.planItems as CampaignPublishPlanWorkflowResponse['planItems'])
    : [];
  if (planItems.length === 0) {
    return null;
  }
  return {
    workflow,
    node,
    action: resumedWorkflowAction(workflow, node, output),
    artifact: resumedWorkflowArtifact(workflow, node, 'campaign_publish_plan', node.status === 'completed' ? 'accepted' : 'active', output),
    planItems,
    summary: typeof output.summary === 'string' ? output.summary : '',
    warnings: Array.isArray(output.warnings) ? (output.warnings as string[]) : [],
  };
}

export function campaignPublishMaterializationResponseFromAgentSession(response: AgentSessionResponse): CampaignPublishMaterializationWorkflowResponse | null {
  const workflow = response.activeWorkflow;
  const node = response.currentNode;
  if (!workflow || !node || node.nodeKey !== 'publish_plan' && node.nodeKey !== 'publish_materialization') {
    return null;
  }
  const output = node.output ?? {};
  const result = Array.isArray(output.result)
    ? (output.result as CampaignPublishMaterializationWorkflowResponse['result'])
    : [];
  if (result.length === 0) {
    return null;
  }
  return {
    workflow,
    node,
    action: resumedWorkflowAction(workflow, node, output),
    artifact: resumedWorkflowArtifact(workflow, node, 'campaign_publish_materialization', 'accepted', output),
    result,
    summary: typeof output.summary === 'string' ? output.summary : '',
    warnings: Array.isArray(output.warnings) ? (output.warnings as string[]) : [],
  };
}

export function campaignKnowledgeContextResponseFromAgentMessage(
  message: AgentChatMessage,
  workflow: CampaignWorkflow,
): CampaignKnowledgeContextWorkflowResponse | null {
  if (!campaignAgentMessageHasAction(message, campaignAgentStructuredActions.knowledgeContextGenerated)) {
    return null;
  }
  const output = messagePayload(message);
  const plan = (typeof output.plan === 'object' && output.plan ? output.plan : {}) as CampaignKnowledgeContextWorkflowResponse['plan'];
  const node = replayWorkflowNode(workflow, message, 'knowledge_context_selection', '扫描知识库上下文', 'waiting_user', output);
  return {
    workflow,
    node,
    action: replayWorkflowAction(workflow, node, message, output),
    artifact: replayWorkflowArtifact(workflow, node, message, 'campaign_knowledge_context', 'active', output),
    plan: {
      intent: typeof plan.intent === 'string' ? plan.intent : '',
      semanticQueries: Array.isArray(plan.semanticQueries) ? plan.semanticQueries : [],
      keywordQueries: Array.isArray(plan.keywordQueries) ? plan.keywordQueries : [],
    },
    candidates: Array.isArray(output.candidates) ? (output.candidates as CampaignKnowledgeCandidate[]) : [],
    scanAssessment: campaignKnowledgeScanAssessmentFromUnknown(output.scanAssessment),
    recommendations: Array.isArray(output.recommendations)
      ? (output.recommendations as CampaignKnowledgeContextWorkflowResponse['recommendations'])
      : [],
    recommendedKnowledgeBaseIds: stringArrayFromUnknown(output.recommendedKnowledgeBaseIds),
    summary: typeof output.summary === 'string' ? output.summary : message.text,
    warnings: stringArrayFromUnknown(output.warnings),
  };
}

export function campaignAccountResourceResponseFromAgentMessage(
  message: AgentChatMessage,
  workflow: CampaignWorkflow,
): CampaignAccountResourceWorkflowResponse | null {
  if (!campaignAgentMessageHasAction(message, campaignAgentStructuredActions.accountResourceGenerated)) {
    return null;
  }
  const output = messagePayload(message);
  const node = replayWorkflowNode(workflow, message, 'account_resource_selection', '扫描账号资源', 'waiting_user', output);
  return {
    workflow,
    node,
    action: replayWorkflowAction(workflow, node, message, output),
    artifact: replayWorkflowArtifact(workflow, node, message, 'campaign_account_resource', 'active', output),
    availableAccounts: campaignAccountCandidatesFromUnknown(output.availableAccounts),
    recommendedAccountIds: stringArrayFromUnknown(output.recommendedAccountIds),
    blockedAccounts: campaignAccountCandidatesFromUnknown(output.blockedAccounts),
    readiness: campaignAccountReadinessFromUnknown(output.readiness),
    summary: typeof output.summary === 'string' ? output.summary : message.text,
    warnings: stringArrayFromUnknown(output.warnings),
  };
}

export function campaignContentPlanResponseFromAgentMessage(
  message: AgentChatMessage,
  workflow: CampaignWorkflow,
): CampaignContentPlanWorkflowResponse | null {
  if (!campaignAgentMessageHasAction(message, campaignAgentStructuredActions.contentPlanGenerated)) {
    return null;
  }
  const output = messagePayload(message);
  const plan = campaignContentPlanFromUnknown(output.plan);
  if (!plan) {
    return null;
  }
  const node = replayWorkflowNode(workflow, message, 'content_plan', '生成内容规划', 'waiting_user', output);
  return {
    workflow,
    node,
    action: replayWorkflowAction(workflow, node, message, output),
    artifact: replayWorkflowArtifact(workflow, node, message, 'campaign_content_plan', 'active', output),
    plan,
    summary: typeof output.summary === 'string' ? output.summary : plan.strategySummary || message.text,
    warnings: stringArrayFromUnknown(output.warnings),
  };
}

export function campaignContentMaterializationResponseFromAgentMessage(
  message: AgentChatMessage,
  workflow: CampaignWorkflow,
): CampaignContentMaterializationWorkflowResponse | null {
  if (!campaignAgentMessageHasAction(message, campaignAgentStructuredActions.contentMaterialized)) {
    return null;
  }
  const output = messagePayload(message);
  if (!output.campaign || typeof output.campaign !== 'object' || !output.result || typeof output.result !== 'object') {
    return null;
  }
  const node = replayWorkflowNode(workflow, message, 'content_materialization', '创建内容任务', 'completed', output);
  return {
    workflow,
    node,
    action: replayWorkflowAction(workflow, node, message, output),
    artifact: replayWorkflowArtifact(workflow, node, message, 'campaign_content_materialization', 'accepted', output),
    campaign: output.campaign as CampaignContentMaterializationWorkflowResponse['campaign'],
    result: output.result as CampaignContentMaterializationWorkflowResponse['result'],
    summary: typeof output.summary === 'string' ? output.summary : message.text,
    warnings: stringArrayFromUnknown(output.warnings),
  };
}

export function campaignContentGenerationResponseFromAgentMessage(
  message: AgentChatMessage,
  workflow: CampaignWorkflow,
): CampaignContentGenerationWorkflowResponse | null {
  if (!campaignAgentMessageHasAction(message, campaignAgentStructuredActions.contentGenerationGenerated)) {
    return null;
  }
  const output = messagePayload(message);
  const generatedItems = Array.isArray(output.generatedItems)
    ? (output.generatedItems as CampaignContentGenerationWorkflowResponse['generatedItems'])
    : [];
  if (generatedItems.length === 0) {
    return null;
  }
  const node = replayWorkflowNode(workflow, message, 'content_generation', '生成正文草稿', 'waiting_user', output);
  return {
    workflow,
    node,
    action: replayWorkflowAction(workflow, node, message, output),
    artifact: replayWorkflowArtifact(workflow, node, message, 'campaign_content_generation', 'active', output),
    generatedItems,
    calendarItemCount: typeof output.calendarItemCount === 'number' ? output.calendarItemCount : generatedItems.length,
    summary: typeof output.summary === 'string' ? output.summary : message.text,
    warnings: stringArrayFromUnknown(output.warnings),
  };
}

export function campaignPublishPlanResponseFromAgentMessage(
  message: AgentChatMessage,
  workflow: CampaignWorkflow,
): CampaignPublishPlanWorkflowResponse | null {
  if (!campaignAgentMessageHasAction(message, campaignAgentStructuredActions.publishPlanGenerated)) {
    return null;
  }
  const output = messagePayload(message);
  const planItems = Array.isArray(output.planItems)
    ? (output.planItems as CampaignPublishPlanWorkflowResponse['planItems'])
    : [];
  if (planItems.length === 0) {
    return null;
  }
  const node = replayWorkflowNode(workflow, message, 'publish_plan', '生成发布计划', 'waiting_user', output);
  return {
    workflow,
    node,
    action: replayWorkflowAction(workflow, node, message, output),
    artifact: replayWorkflowArtifact(workflow, node, message, 'campaign_publish_plan', 'active', output),
    planItems,
    summary: typeof output.summary === 'string' ? output.summary : message.text,
    warnings: stringArrayFromUnknown(output.warnings),
  };
}

export function campaignPublishMaterializationResponseFromAgentMessage(
  message: AgentChatMessage,
  workflow: CampaignWorkflow,
): CampaignPublishMaterializationWorkflowResponse | null {
  if (!campaignAgentMessageHasAction(message, campaignAgentStructuredActions.publishPlanConfirm)) {
    return null;
  }
  const output = messagePayload(message);
  const result = Array.isArray(output.result)
    ? (output.result as CampaignPublishMaterializationWorkflowResponse['result'])
    : [];
  if (result.length === 0) {
    return null;
  }
  const node = replayWorkflowNode(workflow, message, 'publish_plan', '确认发布计划', 'completed', output);
  return {
    workflow,
    node,
    action: replayWorkflowAction(workflow, node, message, output),
    artifact: replayWorkflowArtifact(workflow, node, message, 'campaign_publish_materialization', 'accepted', output),
    result,
    summary: typeof output.summary === 'string' ? output.summary : message.text,
    warnings: stringArrayFromUnknown(output.warnings),
  };
}

function messagePayload(message: AgentChatMessage) {
  return message.payload ?? {};
}

function messageCreatedAt(workflow: CampaignWorkflow, message: AgentChatMessage) {
  return message.createdAt || workflow.updatedAt || workflow.createdAt;
}

function replayWorkflowNode(
  workflow: CampaignWorkflow,
  message: AgentChatMessage,
  nodeKey: string,
  title: string,
  status: CampaignWorkflowNode['status'],
  output: Record<string, unknown>,
): CampaignWorkflowNode {
  const createdAt = messageCreatedAt(workflow, message);
  return {
    id: message.nodeId || '',
    workspaceId: workflow.workspaceId,
    workflowId: workflow.id,
    nodeKey,
    nodeType: 'agent_message_replay',
    title,
    status,
    input: {},
    output,
    errorMessage: '',
    requiresUserAction: status === 'waiting_user',
    completedAt: status === 'completed' ? createdAt : undefined,
    createdAt,
    updatedAt: createdAt,
  };
}

function replayWorkflowAction(
  workflow: CampaignWorkflow,
  node: CampaignWorkflowNode,
  message: AgentChatMessage,
  output: Record<string, unknown>,
): CampaignWorkflowAction {
  return {
    id: '',
    workspaceId: workflow.workspaceId,
    workflowId: workflow.id,
    nodeId: node.id,
    actorType: message.actor === 'ai' ? 'ai' : message.actor === 'user' ? 'user' : 'system',
    actorUserId: '',
    actionType: campaignAgentMessageAction(message) || 'agent_message_replay',
    input: {},
    output,
    targetType: '',
    targetId: '',
    generationRequestId: '',
    createdAt: messageCreatedAt(workflow, message),
  };
}

function replayWorkflowArtifact(
  workflow: CampaignWorkflow,
  node: CampaignWorkflowNode,
  message: AgentChatMessage,
  artifactType: string,
  status: CampaignWorkflowArtifact['status'],
  content: Record<string, unknown>,
): CampaignWorkflowArtifact {
  return {
    id: typeof content.artifactId === 'string' ? content.artifactId : '',
    workspaceId: workflow.workspaceId,
    workflowId: workflow.id,
    nodeId: node.id,
    artifactType,
    version: 0,
    status,
    content,
    sourceActionId: '',
    generationRequestId: '',
    createdByType: message.actor === 'ai' ? 'ai' : 'system',
    createdByUserId: '',
    createdAt: messageCreatedAt(workflow, message),
  };
}

function campaignKnowledgeScanAssessmentFromUnknown(value: unknown): CampaignKnowledgeContextWorkflowResponse['scanAssessment'] {
  if (!value || typeof value !== 'object') {
    return defaultCampaignKnowledgeScanAssessment();
  }
  const raw = value as Record<string, unknown>;
  const status =
    raw.status === 'ready' || raw.status === 'needs_more_facts' || raw.status === 'insufficient_facts'
      ? raw.status
      : 'insufficient_facts';
  const recommendedAction =
    raw.recommendedAction === 'continue' || raw.recommendedAction === 'add_facts' || raw.recommendedAction === 'continue_with_warning'
      ? raw.recommendedAction
      : status === 'ready'
        ? 'continue'
        : status === 'needs_more_facts'
          ? 'add_facts'
          : 'continue_with_warning';
  return {
    status,
    confidence: typeof raw.confidence === 'number' ? Math.max(0, Math.min(1, raw.confidence)) : 0,
    recommendedAction,
    reasons: Array.isArray(raw.reasons) ? raw.reasons.filter((item): item is string => typeof item === 'string') : [],
    blocking: raw.blocking === true,
  };
}

function campaignAccountReadinessFromUnknown(value: unknown): CampaignAccountResourceWorkflowResponse['readiness'] {
  if (!value || typeof value !== 'object') {
    return defaultCampaignAccountReadiness();
  }
  const raw = value as Record<string, unknown>;
  const status =
    raw.status === 'ready' || raw.status === 'needs_setup' || raw.status === 'blocked'
      ? raw.status
      : 'blocked';
  const recommendedAction =
    raw.recommendedAction === 'continue' || raw.recommendedAction === 'review_accounts' || raw.recommendedAction === 'connect_account'
      ? raw.recommendedAction
      : status === 'ready'
        ? 'continue'
        : status === 'needs_setup'
          ? 'review_accounts'
          : 'connect_account';
  return {
    status,
    confidence: typeof raw.confidence === 'number' ? Math.max(0, Math.min(1, raw.confidence)) : 0,
    recommendedAction,
    reasons: Array.isArray(raw.reasons) ? raw.reasons.filter((item): item is string => typeof item === 'string') : [],
    blocking: raw.blocking === true || status === 'blocked',
  };
}

function campaignAccountCandidatesFromUnknown(value: unknown): CampaignAccountResourceCandidate[] {
  return Array.isArray(value) ? (value as CampaignAccountResourceCandidate[]) : [];
}

function campaignContentPlanFromUnknown(value: unknown): CampaignContentPlan | null {
  if (!value || typeof value !== 'object') {
    return null;
  }
  const raw = value as Record<string, unknown>;
  return {
    objective: typeof raw.objective === 'string' ? raw.objective : '',
    planningPeriod: typeof raw.planningPeriod === 'string' ? raw.planningPeriod : '',
    strategySummary: typeof raw.strategySummary === 'string' ? raw.strategySummary : '',
    items: Array.isArray(raw.items) ? (raw.items as CampaignContentPlan['items']) : [],
    risks: Array.isArray(raw.risks) ? (raw.risks as string[]) : [],
    assumptions: Array.isArray(raw.assumptions) ? (raw.assumptions as string[]) : [],
  };
}

function stringArrayFromUnknown(value: unknown) {
  return Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : [];
}
