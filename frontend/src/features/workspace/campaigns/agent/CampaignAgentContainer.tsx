import { useCallback, useEffect, useRef, useState } from 'react';
import { Button, CircularProgress, Dialog, DialogActions, DialogContent, DialogTitle, Stack, TextField, Typography } from '@mui/material';
import AutoAwesomeOutlinedIcon from '@mui/icons-material/AutoAwesomeOutlined';
import AutorenewIcon from '@mui/icons-material/Autorenew';
import FactCheckOutlinedIcon from '@mui/icons-material/FactCheckOutlined';
import {
  cancelAgentSession,
  continueCampaignAccountResource,
  continueCampaignContentPlan,
  confirmCampaignContentGeneration,
  confirmCampaignGoalBrief,
  confirmCampaignPublishPlan,
  continueCampaignKnowledgeContext,
  createAgentSession,
  createCampaignAccountResource,
  createCampaignContentGeneration,
  createCampaignContentPlan,
  createCampaignGoalBriefWorkflow,
  createCampaignKnowledgeContext,
  createCampaignPublishPlan,
  discardCampaignWorkflow,
  hideAgentSession,
  materializeCampaignContent,
  regenerateCampaignGoalBrief,
} from '../../../../api';
import { AgentOverlay } from '../../../../components/agent/AgentOverlay';
import type { AgentChatMessage } from '../../../../components/agent/AgentOverlay';
import type {
  AgentMessage,
  AgentSession,
  AgentSessionResponse,
  CampaignAccountResourceWorkflowResponse,
  CampaignContentGenerationWorkflowResponse,
  CampaignContentMaterializationWorkflowResponse,
  CampaignContentPlanWorkflowResponse,
  CampaignGoalBriefWorkflowResponse,
  CampaignKnowledgeContextWorkflowResponse,
  CampaignPublishMaterializationWorkflowResponse,
  CampaignPublishPlanWorkflowResponse,
} from '../../../../types';
import { CampaignAgentAccountResourceBlock } from './CampaignAgentAccountResourceBlock';
import { CampaignAgentBriefEditor } from './CampaignAgentBriefEditor';
import { CampaignAgentContentGenerationBlock } from './CampaignAgentContentGenerationBlock';
import { CampaignAgentContentMaterializationBlock } from './CampaignAgentContentMaterializationBlock';
import { CampaignAgentContentPlanBlock } from './CampaignAgentContentPlanBlock';
import { CampaignAgentKnowledgeContextBlock } from './CampaignAgentKnowledgeContextBlock';
import { CampaignAgentPublishMaterializationBlock, CampaignAgentPublishPlanBlock } from './CampaignAgentPublishPlanBlock';
import {
  agentMessageToChatMessage,
  agentStatusLabel,
  agentSubtitle,
  campaignAccountContinueButtonLabel,
  campaignAccountResourceResponseFromAgentMessage,
  campaignAccountResourceResponseFromAgentSession,
  campaignAccountScanLabel,
  campaignAgentMessageHasAction,
  campaignAgentRevealDelayMs,
  campaignAgentStructuredActions,
  campaignAgentTypingMessageId,
  campaignBriefFormToPayload,
  campaignBriefToForm,
  campaignContentGenerationButtonLabel,
  campaignContentGenerationConfirmButtonLabel,
  campaignContentGenerationResponseFromAgentMessage,
  campaignContentGenerationResponseFromAgentSession,
  campaignContentMaterializationButtonLabel,
  campaignContentMaterializationResponseFromAgentMessage,
  campaignContentMaterializationResponseFromAgentSession,
  campaignContentPlanButtonLabel,
  campaignContentPlanContinueButtonLabel,
  campaignContentPlanResponseFromAgentMessage,
  campaignContentPlanResponseFromAgentSession,
  campaignGoalBriefResponseFromAgentSession,
  campaignKnowledgeContextResponseFromAgentMessage,
  campaignKnowledgeContextResponseFromAgentSession,
  campaignKnowledgeContinueButtonLabel,
  campaignKnowledgeScanLabel,
  campaignPublishMaterializationResponseFromAgentMessage,
  campaignPublishMaterializationResponseFromAgentSession,
  campaignPublishPlanButtonLabel,
  campaignPublishPlanConfirmButtonLabel,
  campaignPublishPlanResponseFromAgentMessage,
  campaignPublishPlanResponseFromAgentSession,
  emptyCampaignAgentBriefForm,
  hasAgentAction,
  hasCampaignAgentMessageAction,
  mergeAgentChatMessages,
  wait,
} from './model';
import type { CampaignAgentBriefFormState } from './model';

const campaignBriefEditorMessageId = 'campaign-agent-brief-editor';
const campaignKnowledgeContextMessageId = 'campaign-agent-knowledge-context';
const campaignAccountResourceMessageId = 'campaign-agent-account-resource';
const campaignContentPlanMessageId = 'campaign-agent-content-plan';
const campaignContentMaterializationMessageId = 'campaign-agent-content-materialization';
const campaignContentGenerationMessageId = 'campaign-agent-content-generation';
const campaignPublishPlanMessageId = 'campaign-agent-publish-plan';
const campaignPublishMaterializationMessageId = 'campaign-agent-publish-materialization';

export type CampaignAgentChangeEvent = {
  notice?: string;
  refreshWorkspace?: boolean;
};

type CampaignAgentContainerProps = {
  token: string;
  workspaceId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onChanged?: (event: CampaignAgentChangeEvent) => void;
};

function errorMessage(err: unknown, fallback: string) {
  return err instanceof Error ? err.message : fallback;
}

function replaceStructuredMessage(messages: AgentChatMessage[], message: AgentChatMessage) {
  return [
    ...messages.filter((item) => item.id !== message.id && item.id !== campaignAgentTypingMessageId),
    message,
  ];
}

function isTerminalSession(session: AgentSession | null) {
  return session?.status === 'completed' || session?.status === 'canceled' || session?.status === 'failed';
}

export function CampaignAgentContainer({ token, workspaceId, open, onOpenChange, onChanged }: CampaignAgentContainerProps) {
  const revealRunRef = useRef(0);
  const previousOpenRef = useRef(false);
  const [session, setSession] = useState<AgentSession | null>(null);
  const [displayMessages, setDisplayMessages] = useState<AgentChatMessage[]>([]);
  const [goalInput, setGoalInput] = useState('');
  const [regenerateInstruction, setRegenerateInstruction] = useState('');
  const [response, setResponse] = useState<CampaignGoalBriefWorkflowResponse | null>(null);
  const [knowledgeContext, setKnowledgeContext] = useState<CampaignKnowledgeContextWorkflowResponse | null>(null);
  const [accountResource, setAccountResource] = useState<CampaignAccountResourceWorkflowResponse | null>(null);
  const [contentPlan, setContentPlan] = useState<CampaignContentPlanWorkflowResponse | null>(null);
  const [contentMaterialization, setContentMaterialization] = useState<CampaignContentMaterializationWorkflowResponse | null>(null);
  const [contentGeneration, setContentGeneration] = useState<CampaignContentGenerationWorkflowResponse | null>(null);
  const [publishPlan, setPublishPlan] = useState<CampaignPublishPlanWorkflowResponse | null>(null);
  const [publishMaterialization, setPublishMaterialization] = useState<CampaignPublishMaterializationWorkflowResponse | null>(null);
  const [briefForm, setBriefForm] = useState<CampaignAgentBriefFormState>(() => emptyCampaignAgentBriefForm());
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [issues, setIssues] = useState<string[]>([]);
  const [discardConfirmOpen, setDiscardConfirmOpen] = useState(false);

  const applyAgentSessionResponse = useCallback((sessionResponse: AgentSessionResponse) => {
    revealRunRef.current += 1;
    setSession(sessionResponse.session);
    let nextMessages = (sessionResponse.messages ?? []).map(agentMessageToChatMessage);
    const resumed = campaignGoalBriefResponseFromAgentSession(sessionResponse);
    if (resumed) {
      if (
        resumed.workflow.currentNodeKey === 'goal_brief' &&
        !hasCampaignAgentMessageAction(
          nextMessages,
          campaignAgentStructuredActions.briefGenerated,
          campaignAgentStructuredActions.briefRegenerate,
        )
      ) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignBriefEditorMessageId,
          actor: 'ai',
          text: '请在这里编辑结构化 Brief，然后选择下一步动作。',
          meta: 'campaign_goal_brief',
        });
      }
      const resumedKnowledgeContext = campaignKnowledgeContextResponseFromAgentSession(sessionResponse);
      if (resumedKnowledgeContext && !hasCampaignAgentMessageAction(nextMessages, campaignAgentStructuredActions.knowledgeContextGenerated)) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignKnowledgeContextMessageId,
          actor: 'ai',
          text: '这是本次扫描得到的知识库上下文候选。',
          meta: 'campaign_knowledge_context',
        });
      }
      const resumedAccountResource = campaignAccountResourceResponseFromAgentSession(sessionResponse);
      if (resumedAccountResource && !hasCampaignAgentMessageAction(nextMessages, campaignAgentStructuredActions.accountResourceGenerated)) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignAccountResourceMessageId,
          actor: 'system',
          text: '这是本次扫描得到的账号资源候选。',
          meta: 'campaign_account_resource',
        });
      }
      const resumedContentPlan = campaignContentPlanResponseFromAgentSession(sessionResponse);
      if (resumedContentPlan && !hasCampaignAgentMessageAction(nextMessages, campaignAgentStructuredActions.contentPlanGenerated)) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignContentPlanMessageId,
          actor: 'ai',
          text: '这是本次生成的内容规划。',
          meta: 'campaign_content_plan',
        });
      }
      const resumedContentMaterialization = campaignContentMaterializationResponseFromAgentSession(sessionResponse);
      if (resumedContentMaterialization && !hasCampaignAgentMessageAction(nextMessages, campaignAgentStructuredActions.contentMaterialized)) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignContentMaterializationMessageId,
          actor: 'system',
          text: '内容规划已落地为战役资源。',
          meta: 'campaign_content_materialization',
        });
      }
      const resumedContentGeneration = campaignContentGenerationResponseFromAgentSession(sessionResponse);
      if (resumedContentGeneration && !hasCampaignAgentMessageAction(nextMessages, campaignAgentStructuredActions.contentGenerationGenerated)) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignContentGenerationMessageId,
          actor: 'ai',
          text: '这是本次生成的正文草稿。',
          meta: 'campaign_content_generation',
        });
      }
      const resumedPublishPlan = campaignPublishPlanResponseFromAgentSession(sessionResponse);
      if (resumedPublishPlan && !hasCampaignAgentMessageAction(nextMessages, campaignAgentStructuredActions.publishPlanGenerated)) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignPublishPlanMessageId,
          actor: 'system',
          text: '这是本次生成的发布计划。',
          meta: 'campaign_publish_plan',
        });
      }
      const resumedPublishMaterialization = campaignPublishMaterializationResponseFromAgentSession(sessionResponse);
      if (resumedPublishMaterialization && !hasCampaignAgentMessageAction(nextMessages, campaignAgentStructuredActions.publishPlanConfirm)) {
        nextMessages = replaceStructuredMessage(nextMessages, {
          id: campaignPublishMaterializationMessageId,
          actor: 'system',
          text: '发布计划已创建定时任务。',
          meta: 'campaign_publish_materialization',
        });
      }
      setDisplayMessages(nextMessages);
      setResponse(resumed);
      setBriefForm(campaignBriefToForm(resumed.workflow.brief));
      setKnowledgeContext(resumedKnowledgeContext);
      setAccountResource(resumedAccountResource);
      setContentPlan(resumedContentPlan);
      setContentMaterialization(resumedContentMaterialization);
      setContentGeneration(resumedContentGeneration);
      setPublishPlan(resumedPublishPlan);
      setPublishMaterialization(resumedPublishMaterialization);
      return;
    }
    setDisplayMessages(nextMessages);
    setResponse(null);
    setKnowledgeContext(null);
    setAccountResource(null);
    setContentPlan(null);
    setContentMaterialization(null);
    setContentGeneration(null);
    setPublishPlan(null);
    setPublishMaterialization(null);
    setBriefForm(emptyCampaignAgentBriefForm());
  }, []);

  const resetState = useCallback(() => {
    revealRunRef.current += 1;
    setSession(null);
    setDisplayMessages([]);
    setGoalInput('');
    setRegenerateInstruction('');
    setResponse(null);
    setKnowledgeContext(null);
    setAccountResource(null);
    setContentPlan(null);
    setContentMaterialization(null);
    setContentGeneration(null);
    setPublishPlan(null);
    setPublishMaterialization(null);
    setBriefForm(emptyCampaignAgentBriefForm());
    setLoading(false);
    setError(null);
    setIssues([]);
    setDiscardConfirmOpen(false);
  }, []);

  const openCampaignAgent = useCallback(async () => {
    setError(null);
    setLoading(true);
    try {
      const sessionResponse = await createAgentSession(token, workspaceId, {
        agentKey: 'campaign_agent',
        surface: 'campaigns',
        entryIntent: 'campaign.create',
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      applyAgentSessionResponse(sessionResponse);
    } catch (err) {
      setError(errorMessage(err, 'Agent 会话创建失败'));
    } finally {
      setLoading(false);
    }
  }, [applyAgentSessionResponse, token, workspaceId]);

  useEffect(() => {
    resetState();
    previousOpenRef.current = false;
  }, [resetState, token, workspaceId]);

  useEffect(() => {
    if (open && !previousOpenRef.current) {
      if (!session || isTerminalSession(session)) {
        if (session) {
          resetState();
        }
        void openCampaignAgent();
      }
    }
    previousOpenRef.current = open;
  }, [open, openCampaignAgent, resetState, session]);

  const queueExchange = (userText: string, typingText: string) => {
    const revealRun = revealRunRef.current + 1;
    revealRunRef.current = revealRun;
    const timestamp = Date.now();
    setDisplayMessages((current) => [
      ...current.filter((message) => message.id !== campaignAgentTypingMessageId),
      {
        id: `campaign-agent-local-user-${timestamp}`,
        actor: 'user',
        text: userText,
      },
      {
        id: campaignAgentTypingMessageId,
        actor: 'ai',
        text: typingText,
        typing: true,
      },
    ]);
    return revealRun;
  };

  const removeTyping = () => {
    setDisplayMessages((current) => current.filter((message) => message.id !== campaignAgentTypingMessageId));
  };

  const clearAfterContentPlan = () => {
    setContentMaterialization(null);
    setContentGeneration(null);
    setPublishPlan(null);
    setPublishMaterialization(null);
  };

  const clearAfterAccountResource = () => {
    setContentPlan(null);
    clearAfterContentPlan();
  };

  const clearAfterKnowledgeContext = () => {
    setAccountResource(null);
    clearAfterAccountResource();
  };

  const clearAfterBrief = () => {
    setKnowledgeContext(null);
    clearAfterKnowledgeContext();
  };

  const revealMessages = async (
    revealRun: number,
    messages?: AgentMessage[],
    shouldSkip?: (message: AgentMessage) => boolean,
  ) => {
    const chatMessages = (messages ?? [])
      .filter((message) => !shouldSkip?.(message))
      .map(agentMessageToChatMessage);

    removeTyping();
    for (const message of chatMessages) {
      if (revealRunRef.current !== revealRun) {
        return false;
      }
      await wait(campaignAgentRevealDelayMs);
      if (revealRunRef.current !== revealRun) {
        return false;
      }
      setDisplayMessages((current) => mergeAgentChatMessages(current, [message]));
    }
    return revealRunRef.current === revealRun;
  };

  const hideCampaignAgent = async () => {
    const sessionId = session?.id;
    onOpenChange(false);
    if (!sessionId) {
      return;
    }
    try {
      const sessionResponse = await hideAgentSession(token, workspaceId, sessionId);
      applyAgentSessionResponse(sessionResponse);
    } catch {
      setSession((current) => (current ? { ...current, windowState: 'hidden' } : current));
    }
  };

  const requestDiscardWorkflow = () => {
    if (loading || !hasAgentAction(session, 'discard')) {
      return;
    }
    setDiscardConfirmOpen(true);
  };

  const startGoalBrief = async () => {
    if (!goalInput.trim()) {
      setError('请先输入战役目标');
      return;
    }
    if (!session?.id) {
      setError('请先打开 Agent 会话');
      return;
    }
    const trimmedGoalInput = goalInput.trim();
    const revealRun = queueExchange(trimmedGoalInput, '正在拆解战役目标');
    setGoalInput('');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const goalResponse = await createCampaignGoalBriefWorkflow(token, workspaceId, {
        goalInput: trimmedGoalInput,
        automationMode: 'semi_auto',
        approvalPolicy: 'review_before_publish',
        agentSessionId: session.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (goalResponse.agentSession) {
        setSession(goalResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        goalResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'submit_goal' && message.contentText === trimmedGoalInput,
	      );
	      setResponse(goalResponse);
	      clearAfterBrief();
	      setBriefForm(campaignBriefToForm(goalResponse.workflow.brief));
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '战役目标理解失败'));
    } finally {
      setLoading(false);
    }
  };

  const regenerateBrief = async () => {
    const workflowId = response?.workflow.id;
    if (!workflowId) {
      setError('请先生成战役目标 Brief');
      return;
    }
    const instruction = regenerateInstruction.trim();
    const revealRun = queueExchange(instruction || '重新生成 Brief', '正在重新生成 Brief');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const goalResponse = await regenerateCampaignGoalBrief(token, workspaceId, workflowId, {
        instruction,
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (goalResponse.agentSession) {
        setSession(goalResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        goalResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'brief_regenerate',
	      );
	      setResponse(goalResponse);
	      clearAfterBrief();
	      setBriefForm(campaignBriefToForm(goalResponse.workflow.brief));
	      setRegenerateInstruction('');
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '重新生成 Brief 失败'));
    } finally {
      setLoading(false);
    }
  };

  const confirmBrief = async () => {
    const workflowId = response?.workflow.id;
    if (!workflowId) {
      setError('请先生成战役目标 Brief');
      return;
    }
    const brief = campaignBriefFormToPayload(briefForm);
    if (!brief.objective) {
      setError('目标不能为空');
      return;
    }
    const revealRun = queueExchange('AI 校验并确认', '正在校验 Brief');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const { response: goalResponse, accepted } = await confirmCampaignGoalBrief(token, workspaceId, workflowId, {
        brief,
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (goalResponse.agentSession) {
        setSession(goalResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        goalResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'brief_confirm',
	      );
	      setResponse(goalResponse);
	      clearAfterBrief();
	      setBriefForm(campaignBriefToForm(goalResponse.workflow.brief));
	      setIssues(goalResponse.issues ?? []);
      if (accepted) {
        onChanged?.({ notice: '战役目标 Brief 已确认，下一步可接入上下文扫描。' });
      }
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, 'Brief 校验失败'));
    } finally {
      setLoading(false);
    }
  };

  const scanKnowledgeContext = async () => {
    const workflowId = response?.workflow.id;
    if (!workflowId) {
      setError('请先确认战役目标 Brief');
      return;
    }
    const scanLabel = campaignKnowledgeScanLabel(Boolean(knowledgeContext));
    const revealRun = queueExchange(scanLabel, '正在检索知识库上下文并计算置信分');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const knowledgeResponse = await createCampaignKnowledgeContext(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (knowledgeResponse.agentSession) {
        setSession(knowledgeResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        knowledgeResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'run_knowledge_context',
	      );
	      setKnowledgeContext(knowledgeResponse);
	      clearAfterKnowledgeContext();
	      setResponse((current) => (current ? { ...current, workflow: knowledgeResponse.workflow } : current));
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '知识库上下文扫描失败'));
    } finally {
      setLoading(false);
    }
  };

  const continueKnowledgeContext = async () => {
    const workflowId = knowledgeContext?.workflow.id || response?.workflow.id;
    if (!workflowId) {
      setError('请先完成知识库检索评估');
      return;
    }
    const assessment = knowledgeContext?.scanAssessment;
    const revealRun = queueExchange(campaignKnowledgeContinueButtonLabel(assessment?.status), '正在确认知识上下文');
    setLoading(true);
    setError(null);
    try {
      const knowledgeResponse = await continueCampaignKnowledgeContext(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
          scanAssessmentStatus: assessment?.status,
          confidence: assessment?.confidence,
        },
      });
      if (knowledgeResponse.agentSession) {
        setSession(knowledgeResponse.agentSession);
      }
	      await revealMessages(
	        revealRun,
	        knowledgeResponse.agentMessages,
	        (message) => message.actorType === 'user' && message.actionType === 'continue',
	      );
	      clearAfterKnowledgeContext();
	      setResponse((current) => (current ? { ...current, workflow: knowledgeResponse.workflow } : current));
	      onChanged?.({ notice: '知识上下文已确认，下一步可扫描账号资源。' });
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '继续流程失败'));
    } finally {
      setLoading(false);
    }
  };

  const scanAccountResource = async () => {
    const workflowId = response?.workflow.id || knowledgeContext?.workflow.id;
    if (!workflowId) {
      setError('请先确认知识库上下文');
      return;
    }
    const scanLabel = campaignAccountScanLabel(Boolean(accountResource));
    const revealRun = queueExchange(scanLabel, '正在扫描工作区账号资源');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const accountResponse = await createCampaignAccountResource(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (accountResponse.agentSession) {
        setSession(accountResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        accountResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'run_account_resource',
	      );
	      setAccountResource(accountResponse);
	      clearAfterAccountResource();
	      setResponse((current) => (current ? { ...current, workflow: accountResponse.workflow } : current));
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '账号资源扫描失败'));
    } finally {
      setLoading(false);
    }
  };

  const continueAccountResource = async () => {
    const workflowId = accountResource?.workflow.id || response?.workflow.id;
    if (!workflowId) {
      setError('请先完成账号资源扫描');
      return;
    }
    const readiness = accountResource?.readiness;
    const revealRun = queueExchange(campaignAccountContinueButtonLabel(readiness?.status), '正在确认账号资源');
    setLoading(true);
    setError(null);
    try {
      const accountResponse = await continueCampaignAccountResource(token, workspaceId, workflowId, {
        selectedAccountIds: accountResource?.recommendedAccountIds ?? [],
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
          readinessStatus: readiness?.status,
          confidence: readiness?.confidence,
        },
      });
      if (accountResponse.agentSession) {
        setSession(accountResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        accountResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'continue',
	      );
	      setAccountResource(accountResponse);
	      clearAfterAccountResource();
	      setResponse((current) => (current ? { ...current, workflow: accountResponse.workflow } : current));
	      onChanged?.({ notice: '账号资源已确认，流程已进入内容规划节点。' });
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '继续流程失败'));
    } finally {
      setLoading(false);
    }
  };

  const generateContentPlan = async () => {
    const workflowId = response?.workflow.id || accountResource?.workflow.id;
    if (!workflowId) {
      setError('请先确认账号资源');
      return;
    }
    const revealRun = queueExchange(campaignContentPlanButtonLabel(Boolean(contentPlan)), '正在生成内容规划');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const planResponse = await createCampaignContentPlan(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (planResponse.agentSession) {
        setSession(planResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        planResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'run_content_plan',
	      );
	      setContentPlan(planResponse);
	      clearAfterContentPlan();
	      setResponse((current) => (current ? { ...current, workflow: planResponse.workflow } : current));
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '内容规划生成失败'));
    } finally {
      setLoading(false);
    }
  };

  const continueContentPlan = async () => {
    const workflowId = contentPlan?.workflow.id || response?.workflow.id;
    if (!workflowId) {
      setError('请先生成内容规划');
      return;
    }
    const revealRun = queueExchange(campaignContentPlanContinueButtonLabel(), '正在确认内容规划');
    setLoading(true);
    setError(null);
    try {
      const planResponse = await continueCampaignContentPlan(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (planResponse.agentSession) {
        setSession(planResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        planResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'continue',
	      );
	      setContentPlan(planResponse);
	      clearAfterContentPlan();
	      setResponse((current) => (current ? { ...current, workflow: planResponse.workflow } : current));
	      onChanged?.({ notice: '内容规划已确认，下一步可创建战役内容任务。' });
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '确认内容规划失败'));
    } finally {
      setLoading(false);
    }
  };

  const materializeContentResources = async () => {
    const workflowId = response?.workflow.id || contentPlan?.workflow.id;
    if (!workflowId) {
      setError('请先确认内容规划');
      return;
    }
    const revealRun = queueExchange(campaignContentMaterializationButtonLabel(), '正在创建战役内容任务');
    setLoading(true);
    setError(null);
    try {
      const materializeResponse = await materializeCampaignContent(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (materializeResponse.agentSession) {
        setSession(materializeResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        materializeResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'materialize_content',
	      );
	      setContentMaterialization(materializeResponse);
	      setContentGeneration(null);
	      setPublishPlan(null);
	      setPublishMaterialization(null);
	      setResponse((current) => (current ? { ...current, workflow: materializeResponse.workflow } : current));
	      onChanged?.({ notice: '内容任务已创建，下一步可生成正文草稿。' });
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '创建内容任务失败'));
    } finally {
      setLoading(false);
    }
  };

  const generateContentDrafts = async () => {
    const workflowId = response?.workflow.id || contentMaterialization?.workflow.id;
    if (!workflowId) {
      setError('请先创建内容任务');
      return;
    }
    const revealRun = queueExchange(campaignContentGenerationButtonLabel(Boolean(contentGeneration)), '正在生成正文草稿');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const generationResponse = await createCampaignContentGeneration(token, workspaceId, workflowId, {
        knowledgeBaseIds: knowledgeContext?.recommendedKnowledgeBaseIds ?? [],
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (generationResponse.agentSession) {
        setSession(generationResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        generationResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'generate_content',
      );
      setContentGeneration(generationResponse);
      setPublishPlan(null);
      setPublishMaterialization(null);
      setResponse((current) => (current ? { ...current, workflow: generationResponse.workflow } : current));
      onChanged?.({ notice: '正文草稿已生成，请确认后绑定到内容任务。' });
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '正文草稿生成失败'));
    } finally {
      setLoading(false);
    }
  };

  const confirmContentDrafts = async () => {
    const workflowId = contentGeneration?.workflow.id || response?.workflow.id;
    if (!workflowId) {
      setError('请先生成正文草稿');
      return;
    }
    const revealRun = queueExchange(campaignContentGenerationConfirmButtonLabel(), '正在确认正文草稿');
    setLoading(true);
    setError(null);
    try {
      const generationResponse = await confirmCampaignContentGeneration(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (generationResponse.agentSession) {
        setSession(generationResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        generationResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'confirm_content',
      );
      setContentGeneration(generationResponse);
      setPublishPlan(null);
      setPublishMaterialization(null);
      setResponse((current) => (current ? { ...current, workflow: generationResponse.workflow } : current));
      onChanged?.({ notice: '正文草稿已确认，下一步可生成发布计划。' });
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '确认正文草稿失败'));
    } finally {
      setLoading(false);
    }
  };

  const generatePublishPlan = async () => {
    const workflowId = response?.workflow.id || contentGeneration?.workflow.id;
    if (!workflowId) {
      setError('请先确认正文草稿');
      return;
    }
    const revealRun = queueExchange(campaignPublishPlanButtonLabel(Boolean(publishPlan)), '正在生成发布计划');
    setLoading(true);
    setError(null);
    setIssues([]);
    try {
      const publishPlanResponse = await createCampaignPublishPlan(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (publishPlanResponse.agentSession) {
        setSession(publishPlanResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        publishPlanResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'generate_publish_plan',
      );
      setPublishPlan(publishPlanResponse);
      setPublishMaterialization(null);
      setResponse((current) => (current ? { ...current, workflow: publishPlanResponse.workflow } : current));
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '发布计划生成失败'));
    } finally {
      setLoading(false);
    }
  };

  const confirmPublishPlan = async () => {
    const workflowId = publishPlan?.workflow.id || response?.workflow.id;
    if (!workflowId) {
      setError('请先生成发布计划');
      return;
    }
    const revealRun = queueExchange(campaignPublishPlanConfirmButtonLabel(), '正在创建定时任务');
    setLoading(true);
    setError(null);
    try {
      const publishResponse = await confirmCampaignPublishPlan(token, workspaceId, workflowId, {
        agentSessionId: session?.id,
        metadata: {
          uiSource: 'campaign_workbench_agent_overlay',
        },
      });
      if (publishResponse.agentSession) {
        setSession(publishResponse.agentSession);
      }
      await revealMessages(
        revealRun,
        publishResponse.agentMessages,
        (message) => message.actorType === 'user' && message.actionType === 'confirm_publish_plan',
      );
      setPublishMaterialization(publishResponse);
      setResponse((current) => (current ? { ...current, workflow: publishResponse.workflow } : current));
      onChanged?.({ notice: '发布计划已确认，定时任务和发布 Job 已创建。', refreshWorkspace: true });
    } catch (err) {
      removeTyping();
      setError(errorMessage(err, '确认发布计划失败'));
    } finally {
      setLoading(false);
    }
  };

  const discardWorkflow = async () => {
    const workflowId = response?.workflow.id;
    if (!workflowId) {
      const sessionId = session?.id;
      if (sessionId) {
        setLoading(true);
        setError(null);
        try {
          await cancelAgentSession(token, workspaceId, sessionId);
          onOpenChange(false);
          resetState();
        } catch (err) {
          setError(errorMessage(err, '退出 Agent 流程失败'));
        } finally {
          setLoading(false);
        }
      }
      if (!sessionId) {
        onOpenChange(false);
        resetState();
      }
      return;
    }
    setLoading(true);
    setError(null);
    try {
      await discardCampaignWorkflow(token, workspaceId, workflowId);
      onChanged?.({ notice: '已丢弃当前战役目标工作流。' });
      onOpenChange(false);
      resetState();
    } catch (err) {
      setError(errorMessage(err, '丢弃工作流失败'));
    } finally {
      setLoading(false);
    }
  };

  const confirmDiscardWorkflow = async () => {
    setDiscardConfirmOpen(false);
    await discardWorkflow();
  };

	const briefConfirmed =
		response?.node.status === 'completed' ||
		response?.workflow.currentNodeKey === 'knowledge_context_selection' ||
		response?.workflow.currentNodeKey === 'account_resource_selection' ||
		response?.workflow.currentNodeKey === 'content_plan' ||
		response?.workflow.currentNodeKey === 'content_materialization' ||
		response?.workflow.currentNodeKey === 'content_generation' ||
		response?.workflow.currentNodeKey === 'publish_plan';
	const workflowCompleted = response?.workflow.status === 'completed' || session?.status === 'completed';
	const confirmed = workflowCompleted || briefConfirmed;
	const canceled = response?.workflow.status === 'canceled' || session?.status === 'canceled';
  const canSubmitGoal = hasAgentAction(session, 'submit_goal') && !response;
  const canReviewBrief = Boolean(response) && hasAgentAction(session, 'confirm') && !confirmed && !canceled;
  const hasKnowledgeScan = Boolean(knowledgeContext);
  const scanKnowledgeLabel = campaignKnowledgeScanLabel(hasKnowledgeScan);
  const inKnowledgeNode = session?.currentNodeKey === 'knowledge_context_selection' || response?.workflow.currentNodeKey === 'knowledge_context_selection';
  const canScanKnowledge = Boolean(response) && inKnowledgeNode && hasAgentAction(session, 'run_knowledge_context') && !canceled;
  const canContinueKnowledge = Boolean(knowledgeContext) && inKnowledgeNode && hasAgentAction(session, 'continue') && !canceled;
  const hasAccountScan = Boolean(accountResource);
  const scanAccountLabel = campaignAccountScanLabel(hasAccountScan);
  const inAccountNode = session?.currentNodeKey === 'account_resource_selection' || response?.workflow.currentNodeKey === 'account_resource_selection';
  const canScanAccount = Boolean(response) && inAccountNode && hasAgentAction(session, 'run_account_resource') && !canceled;
  const canContinueAccount = Boolean(accountResource) && inAccountNode && hasAgentAction(session, 'continue') && !canceled;
  const hasContentPlan = Boolean(contentPlan);
  const inContentPlanNode = session?.currentNodeKey === 'content_plan' || response?.workflow.currentNodeKey === 'content_plan';
  const canGenerateContentPlan = Boolean(response) && inContentPlanNode && hasAgentAction(session, 'run_content_plan') && !canceled && !workflowCompleted;
  const canContinueContentPlan = Boolean(contentPlan) && inContentPlanNode && hasAgentAction(session, 'continue') && !canceled && !workflowCompleted;
	const inContentMaterializationNode = session?.currentNodeKey === 'content_materialization' || response?.workflow.currentNodeKey === 'content_materialization';
	const canMaterializeContent = Boolean(response) && inContentMaterializationNode && hasAgentAction(session, 'materialize_content') && !canceled && !workflowCompleted;
	const hasContentGeneration = Boolean(contentGeneration);
	const inContentGenerationNode = session?.currentNodeKey === 'content_generation' || response?.workflow.currentNodeKey === 'content_generation';
	const currentWorkflowNode = response && response.node.nodeKey === response.workflow.currentNodeKey ? response.node : null;
	const currentNodeStatus = contentGeneration?.node.status || currentWorkflowNode?.status;
	const canGenerateContentDrafts =
		Boolean(response) &&
		inContentGenerationNode &&
		currentNodeStatus !== 'running' &&
		currentNodeStatus !== 'waiting_user' &&
		hasAgentAction(session, 'generate_content') &&
		!canceled &&
		!workflowCompleted;
	const canConfirmContentDrafts = Boolean(contentGeneration) && inContentGenerationNode && hasAgentAction(session, 'confirm_content') && !canceled && !workflowCompleted;
	const hasPublishPlan = Boolean(publishPlan);
	const publishPlanReadyCount = publishPlan?.planItems.filter((item) => item.ready).length ?? 0;
	const inPublishPlanNode = session?.currentNodeKey === 'publish_plan' || response?.workflow.currentNodeKey === 'publish_plan';
	const canGeneratePublishPlan = Boolean(response) && inPublishPlanNode && hasAgentAction(session, 'generate_publish_plan') && !canceled && !workflowCompleted;
	const canConfirmPublishPlan = Boolean(publishPlan) && publishPlanReadyCount > 0 && inPublishPlanNode && hasAgentAction(session, 'confirm_publish_plan') && !canceled && !workflowCompleted;
	const canDiscard = hasAgentAction(session, 'discard') && !loading;
	const hasFooterAction = canSubmitGoal || canReviewBrief || canScanKnowledge || canContinueKnowledge || canScanAccount || canContinueAccount || canGenerateContentPlan || canContinueContentPlan || canMaterializeContent || canGenerateContentDrafts || canConfirmContentDrafts || canGeneratePublishPlan || canConfirmPublishPlan;
  const briefEditor = response ? (
    <CampaignAgentBriefEditor
      value={briefForm}
      onChange={setBriefForm}
      disabled={loading || confirmed || canceled}
    />
  ) : null;
  const knowledgeContextBlock = knowledgeContext ? (
    <CampaignAgentKnowledgeContextBlock response={knowledgeContext} />
  ) : null;
  const accountResourceBlock = accountResource ? (
    <CampaignAgentAccountResourceBlock response={accountResource} />
  ) : null;
  const contentPlanBlock = contentPlan ? (
    <CampaignAgentContentPlanBlock response={contentPlan} />
  ) : null;
	const contentMaterializationBlock = contentMaterialization ? (
		<CampaignAgentContentMaterializationBlock response={contentMaterialization} />
	) : null;
	const contentGenerationBlock = contentGeneration ? (
		<CampaignAgentContentGenerationBlock response={contentGeneration} />
	) : null;
	const publishPlanBlock = publishPlan ? (
		<CampaignAgentPublishPlanBlock response={publishPlan} />
	) : null;
	const publishMaterializationBlock = publishMaterialization ? (
		<CampaignAgentPublishMaterializationBlock response={publishMaterialization} />
	) : null;
  const chatMessages: AgentChatMessage[] = displayMessages;
  const latestBriefEditorMessageId = [...chatMessages]
    .reverse()
    .find((message) => (
      message.id === campaignBriefEditorMessageId ||
      campaignAgentMessageHasAction(
        message,
        campaignAgentStructuredActions.briefGenerated,
        campaignAgentStructuredActions.briefRegenerate,
      )
    ))?.id;
  const statusMessages: AgentChatMessage[] = [
    ...(error ? [{ id: 'campaign-agent-error', actor: 'system' as const, text: error, meta: 'error' }] : []),
    ...(issues.length > 0
      ? [{ id: 'campaign-agent-issues', actor: 'system' as const, text: issues.join(' / '), meta: 'validation' }]
      : []),
  ];
  const messagesWithBrief = [...chatMessages, ...statusMessages]
    .map((message) => {
      if (message.id === latestBriefEditorMessageId && briefEditor) {
        return {
          ...message,
          text: confirmed ? '这是已确认的结构化 Brief。' : canceled ? '这是丢弃前的结构化 Brief。' : '请在这里编辑结构化 Brief，然后选择下一步动作。',
          content: briefEditor,
        };
      }
      const activeWorkflow = response?.workflow;
      if (activeWorkflow) {
        const messageKnowledgeContext = campaignKnowledgeContextResponseFromAgentMessage(message, activeWorkflow);
        if (messageKnowledgeContext) {
          return {
            ...message,
            content: <CampaignAgentKnowledgeContextBlock response={messageKnowledgeContext} />,
          };
        }
        const messageAccountResource = campaignAccountResourceResponseFromAgentMessage(message, activeWorkflow);
        if (messageAccountResource) {
          return {
            ...message,
            content: <CampaignAgentAccountResourceBlock response={messageAccountResource} />,
          };
        }
        const messageContentPlan = campaignContentPlanResponseFromAgentMessage(message, activeWorkflow);
        if (messageContentPlan) {
          return {
            ...message,
            content: <CampaignAgentContentPlanBlock response={messageContentPlan} />,
          };
        }
        const messageContentMaterialization = campaignContentMaterializationResponseFromAgentMessage(message, activeWorkflow);
        if (messageContentMaterialization) {
          return {
            ...message,
            content: <CampaignAgentContentMaterializationBlock response={messageContentMaterialization} />,
          };
        }
        const messageContentGeneration = campaignContentGenerationResponseFromAgentMessage(message, activeWorkflow);
        if (messageContentGeneration) {
          return {
            ...message,
            content: <CampaignAgentContentGenerationBlock response={messageContentGeneration} />,
          };
        }
        const messagePublishPlan = campaignPublishPlanResponseFromAgentMessage(message, activeWorkflow);
        if (messagePublishPlan) {
          return {
            ...message,
            content: <CampaignAgentPublishPlanBlock response={messagePublishPlan} />,
          };
        }
        const messagePublishMaterialization = campaignPublishMaterializationResponseFromAgentMessage(message, activeWorkflow);
        if (messagePublishMaterialization) {
          return {
            ...message,
            content: <CampaignAgentPublishMaterializationBlock response={messagePublishMaterialization} />,
          };
        }
      }
      if (message.id === campaignKnowledgeContextMessageId && knowledgeContextBlock) {
        return {
          ...message,
          content: knowledgeContextBlock,
        };
      }
      if (message.id === campaignAccountResourceMessageId && accountResourceBlock) {
        return {
          ...message,
          content: accountResourceBlock,
        };
      }
      if (message.id === campaignContentPlanMessageId && contentPlanBlock) {
        return {
          ...message,
          content: contentPlanBlock,
        };
      }
		if (message.id === campaignContentMaterializationMessageId && contentMaterializationBlock) {
			return {
				...message,
				content: contentMaterializationBlock,
			};
		}
		if (message.id === campaignContentGenerationMessageId && contentGenerationBlock) {
			return {
				...message,
				content: contentGenerationBlock,
			};
		}
		if (message.id === campaignPublishPlanMessageId && publishPlanBlock) {
			return {
				...message,
				content: publishPlanBlock,
			};
		}
		if (message.id === campaignPublishMaterializationMessageId && publishMaterializationBlock) {
			return {
				...message,
				content: publishMaterializationBlock,
			};
		}
		return message;
	})
    .filter((message) => {
      if (message.id === campaignBriefEditorMessageId || message.id === latestBriefEditorMessageId) {
        return Boolean(briefEditor);
      }
      if (message.id === campaignKnowledgeContextMessageId) {
        return Boolean(knowledgeContextBlock);
      }
      if (message.id === campaignAccountResourceMessageId) {
        return Boolean(accountResourceBlock);
      }
      if (message.id === campaignContentPlanMessageId) {
        return Boolean(contentPlanBlock);
      }
		if (message.id === campaignContentMaterializationMessageId) {
			return Boolean(contentMaterializationBlock);
		}
		if (message.id === campaignContentGenerationMessageId) {
			return Boolean(contentGenerationBlock);
		}
		if (message.id === campaignPublishPlanMessageId) {
			return Boolean(publishPlanBlock);
		}
		if (message.id === campaignPublishMaterializationMessageId) {
			return Boolean(publishMaterializationBlock);
		}
		return true;
	});
  const visibleMessages = messagesWithBrief.length > 0
    ? messagesWithBrief
    : [{
        id: 'campaign-agent-local-intro',
        actor: 'ai' as const,
        text: '打开后我会进入「创建战役」流程。当前节点只接收战役目标，后续节点再选择渠道和账号。',
        meta: 'campaign.create',
      }];

  return (
    <>
      <AgentOverlay
        open={open}
        title="AI 战役 Agent"
        subtitle={agentSubtitle(session, response)}
        statusLabel={agentStatusLabel(session, loading, response)}
        loading={loading}
        messages={visibleMessages}
        onClose={() => void hideCampaignAgent()}
        onDiscard={requestDiscardWorkflow}
        hideDisabled={loading}
        discardDisabled={!canDiscard}
        actionArea={hasFooterAction ? (
          <Stack spacing={1.5}>
            {canSubmitGoal && (
              <>
                <TextField
                  size="small"
                  label="战役目标"
                  value={goalInput}
                  onChange={(event) => {
                    setError(null);
                    setGoalInput(event.target.value);
                  }}
                  multiline
                  minRows={3}
                  disabled={loading}
                />
                <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                  <Button
                    startIcon={loading ? <CircularProgress size={16} /> : <AutoAwesomeOutlinedIcon />}
                    variant="contained"
                    onClick={() => void startGoalBrief()}
                    disabled={loading || !goalInput.trim() || !session?.id}
                  >
                    提交目标
                  </Button>
                </Stack>
              </>
            )}
            {canReviewBrief && (
              <>
                <TextField
                  size="small"
                  label="重新生成要求"
                  value={regenerateInstruction}
                  onChange={(event) => setRegenerateInstruction(event.target.value)}
                  multiline
                  minRows={2}
                  disabled={loading}
                />
                <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                  <Button
                    variant="outlined"
                    startIcon={<AutorenewIcon />}
                    onClick={() => void regenerateBrief()}
                    disabled={loading || !hasAgentAction(session, 'regenerate')}
                  >
                    重新生成
                  </Button>
                  <Button
                    variant="contained"
                    startIcon={loading ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />}
                    onClick={() => void confirmBrief()}
                    disabled={loading || !briefForm.objective.trim() || !hasAgentAction(session, 'confirm')}
                  >
                    AI 校验并确认
                  </Button>
                </Stack>
              </>
            )}
            {canScanKnowledge && (
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                <Button
                  variant="contained"
                  startIcon={loading ? <CircularProgress size={16} /> : <AutoAwesomeOutlinedIcon />}
                  onClick={() => void scanKnowledgeContext()}
                  disabled={loading || !hasAgentAction(session, 'run_knowledge_context')}
                >
                  {scanKnowledgeLabel}
                </Button>
                {canContinueKnowledge && (
                  <Button
                    variant="outlined"
                    startIcon={loading ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />}
                    onClick={() => void continueKnowledgeContext()}
                    disabled={loading}
                  >
                    {campaignKnowledgeContinueButtonLabel(knowledgeContext?.scanAssessment.status)}
                  </Button>
                )}
              </Stack>
            )}
            {!canSubmitGoal && !canReviewBrief && !canScanKnowledge && (
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                {canContinueKnowledge && (
                  <Button
                    variant="contained"
                    startIcon={loading ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />}
                    onClick={() => void continueKnowledgeContext()}
                    disabled={loading}
                  >
                    {campaignKnowledgeContinueButtonLabel(knowledgeContext?.scanAssessment.status)}
                  </Button>
                )}
                {canScanAccount && (
                  <Button
                    variant="contained"
                    startIcon={loading ? <CircularProgress size={16} /> : <AutoAwesomeOutlinedIcon />}
                    onClick={() => void scanAccountResource()}
                    disabled={loading || !hasAgentAction(session, 'run_account_resource')}
                  >
                    {scanAccountLabel}
                  </Button>
                )}
                {canContinueAccount && (
                  <Button
                    variant="outlined"
                    startIcon={loading ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />}
                    onClick={() => void continueAccountResource()}
                    disabled={loading}
                  >
                    {campaignAccountContinueButtonLabel(accountResource?.readiness.status)}
                  </Button>
                )}
                {canGenerateContentPlan && (
                  <Button
                    variant="contained"
                    startIcon={loading ? <CircularProgress size={16} /> : <AutoAwesomeOutlinedIcon />}
                    onClick={() => void generateContentPlan()}
                    disabled={loading || !hasAgentAction(session, 'run_content_plan')}
                  >
                    {campaignContentPlanButtonLabel(hasContentPlan)}
                  </Button>
                )}
                {canContinueContentPlan && (
                  <Button
                    variant="outlined"
                    startIcon={loading ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />}
                    onClick={() => void continueContentPlan()}
                    disabled={loading}
                  >
                    {campaignContentPlanContinueButtonLabel()}
                  </Button>
                )}
	                {canMaterializeContent && (
	                  <Button
	                    variant="contained"
	                    startIcon={loading ? <CircularProgress size={16} /> : <AutoAwesomeOutlinedIcon />}
                    onClick={() => void materializeContentResources()}
                    disabled={loading || !hasAgentAction(session, 'materialize_content')}
                  >
	                    {campaignContentMaterializationButtonLabel()}
	                  </Button>
	                )}
	                {canGenerateContentDrafts && (
	                  <Button
	                    variant="contained"
	                    startIcon={loading ? <CircularProgress size={16} /> : <AutoAwesomeOutlinedIcon />}
	                    onClick={() => void generateContentDrafts()}
	                    disabled={loading || !hasAgentAction(session, 'generate_content')}
	                  >
	                    {campaignContentGenerationButtonLabel(hasContentGeneration)}
	                  </Button>
	                )}
	                {canConfirmContentDrafts && (
	                  <Button
	                    variant="outlined"
	                    startIcon={loading ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />}
	                    onClick={() => void confirmContentDrafts()}
	                    disabled={loading}
	                  >
	                    {campaignContentGenerationConfirmButtonLabel()}
	                  </Button>
	                )}
	                {canGeneratePublishPlan && (
	                  <Button
	                    variant="contained"
	                    startIcon={loading ? <CircularProgress size={16} /> : <AutoAwesomeOutlinedIcon />}
	                    onClick={() => void generatePublishPlan()}
	                    disabled={loading || !hasAgentAction(session, 'generate_publish_plan')}
	                  >
	                    {campaignPublishPlanButtonLabel(hasPublishPlan)}
	                  </Button>
	                )}
	                {canConfirmPublishPlan && (
	                  <Button
	                    variant="contained"
	                    startIcon={loading ? <CircularProgress size={16} /> : <FactCheckOutlinedIcon />}
	                    onClick={() => void confirmPublishPlan()}
	                    disabled={loading}
	                  >
	                    {campaignPublishPlanConfirmButtonLabel()}
	                  </Button>
	                )}
	              </Stack>
	            )}
          </Stack>
        ) : undefined}
      />

      <Dialog
        open={discardConfirmOpen}
        onClose={() => {
          if (!loading) {
            setDiscardConfirmOpen(false);
          }
        }}
        maxWidth="xs"
        fullWidth
        sx={{ zIndex: (theme) => theme.zIndex.modal + 6 }}
      >
        <DialogTitle>丢弃当前工作流</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary">
            此操作会丢弃当前工作流，确认继续？
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDiscardConfirmOpen(false)} disabled={loading}>
            取消
          </Button>
          <Button color="error" variant="contained" onClick={() => void confirmDiscardWorkflow()} disabled={loading || !canDiscard}>
            确认丢弃
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
}
