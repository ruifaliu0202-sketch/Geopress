export type EngagementChannel = 'comment_thread' | 'direct_message';
export type EngagementStatus = 'open' | 'pending' | 'resolved' | 'archived';

export type EngagementConversation = {
  id: string;
  workspaceId: string;
  mediaAccountId: string;
  platformId: string;
  platformType: string;
  channel: EngagementChannel;
  sourceKey: string;
  externalConversationId: string;
  contentId: string;
  publishJobId: string;
  campaignId: string;
  externalContentId: string;
  status: EngagementStatus;
  priority: string;
  assignedUserId: string;
  tags: string[];
  lastSequence: number;
  lastReadSequence: number;
  unreadCount: number;
  lastMessageAt: string;
  version: number;
};

export type EngagementParticipant = {
  id: string;
  role: string;
  displayName: string;
  avatarUrl: string;
};

export type EngagementMessage = {
  id: string;
  participantId: string;
  parentMessageId: string;
  sequence: number;
  kind: string;
  direction: 'inbound' | 'outbound' | 'system';
  source: string;
  externalMessageId: string;
  body: string;
  deliveryStatus: string;
  occurredAt: string;
  sentAt?: string;
};

export type EngagementEvent = {
  id: string;
  actorUserId: string;
  eventType: string;
  beforeState: Record<string, unknown>;
  afterState: Record<string, unknown>;
  occurredAt: string;
};

export type EngagementReplyCommand = {
  id: string;
  conversationId: string;
  outboundMessageId: string;
  mode: 'connector' | 'manual';
  status: string;
  externalMessageId: string;
  resultSummary: Record<string, unknown>;
  errorCode: string;
  errorMessage: string;
  createdAt: string;
  finishedAt?: string;
  replayed: boolean;
};

export type EngagementDetail = {
  conversation: EngagementConversation;
  participants: EngagementParticipant[];
  messages: EngagementMessage[];
  events: EngagementEvent[];
  replies: EngagementReplyCommand[];
  replyMode: 'connector' | 'manual';
};

export type EngagementPage = { items: EngagementConversation[]; nextCursor: string; hasMore: boolean };

export type EngagementFilters = {
  platformId?: string;
  accountId?: string;
  channel?: EngagementChannel | '';
  status?: EngagementStatus | '';
  unread?: boolean;
  cursor?: string;
  limit?: number;
};

export type EngagementImportPayload = {
  mediaAccountId: string;
  sourceDigest: string;
  checkpointCursor?: string;
  conversations: Array<Record<string, unknown>>;
};
