import { useEffect, useState } from 'react';
import {
  Alert, Box, Button, Chip, Divider, Drawer, FormControl, IconButton, InputLabel, MenuItem, Select, Stack, TextField, Tooltip, Typography,
} from '@mui/material';
import CloseIcon from '@mui/icons-material/Close';
import ContentCopyIcon from '@mui/icons-material/ContentCopy';
import DoneAllIcon from '@mui/icons-material/DoneAll';
import SendIcon from '@mui/icons-material/Send';
import PersonAddAltOutlinedIcon from '@mui/icons-material/PersonAddAltOutlined';
import type { WorkspaceMember } from '../../../../types';
import { confirmManualEngagementReply, createEngagementReply, markEngagementRead, patchEngagementConversation } from './api';
import { deliveryStatusLabel, engagementChannelLabel, engagementStatusLabel, engagementStatusOptions, pendingManualReply } from './model';
import type { EngagementDetail, EngagementStatus } from './types';

export function EngagementDetailDrawer({ detail, token, workspaceId, members, canMutate, loading, error, onClose, onChanged, onCreateLead }: {
  detail: EngagementDetail | null; token: string; workspaceId: string; members: WorkspaceMember[]; canMutate: boolean;
  loading: boolean; error: string | null; onClose: () => void; onChanged: () => Promise<void>; onCreateLead?: () => Promise<void>;
}) {
  const [status, setStatus] = useState<EngagementStatus>('open');
  const [assignee, setAssignee] = useState('');
  const [tags, setTags] = useState('');
  const [body, setBody] = useState('');
  const [evidenceNote, setEvidenceNote] = useState('');
  const [actionError, setActionError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (!detail) return;
    setStatus(detail.conversation.status); setAssignee(detail.conversation.assignedUserId); setTags(detail.conversation.tags.join(', ')); setActionError(null);
  }, [detail]);
  if (!detail) return null;
  const conversation = detail.conversation;
  const manual = pendingManualReply(detail.replies);
  const act = async (operation: () => Promise<unknown>) => {
    setBusy(true); setActionError(null);
    try { await operation(); await onChanged(); } catch (err) { setActionError(err instanceof Error ? err.message : '操作失败'); } finally { setBusy(false); }
  };
  return <Drawer anchor="right" open onClose={onClose} PaperProps={{ sx: { width: { xs: '100%', sm: 560 }, maxWidth: '100%' } }}>
    <Stack sx={{ height: '100%' }}>
      <Stack direction="row" alignItems="center" justifyContent="space-between" sx={{ px: 2, py: 1.5, borderBottom: 1, borderColor: 'divider' }}>
        <Box sx={{ minWidth: 0 }}><Typography variant="h6" fontWeight={800}>互动详情</Typography><Typography variant="body2" color="text.secondary">{engagementChannelLabel(conversation.channel)} · {engagementStatusLabel(conversation.status)}</Typography></Box>
        <Tooltip title="关闭"><IconButton onClick={onClose}><CloseIcon /></IconButton></Tooltip>
      </Stack>
      <Stack spacing={2} sx={{ p: 2, overflowY: 'auto', flex: 1 }}>
        {(error || actionError) && <Alert severity="warning">{error || actionError}</Alert>}
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap><Chip size="small" label={engagementChannelLabel(conversation.channel)} /><Chip size="small" color={conversation.unreadCount ? 'warning' : 'default'} label={`未读 ${conversation.unreadCount}`} />{conversation.tags.map((tag) => <Chip size="small" key={tag} label={tag} variant="outlined" />)}</Stack>
        {canMutate && <Stack spacing={1.25}>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
            <FormControl size="small" fullWidth><InputLabel>状态</InputLabel><Select label="状态" value={status} onChange={(event) => setStatus(event.target.value as EngagementStatus)}>{engagementStatusOptions.filter((item) => item.value).map((item) => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}</Select></FormControl>
            <FormControl size="small" fullWidth><InputLabel>负责人</InputLabel><Select label="负责人" value={assignee} onChange={(event) => setAssignee(String(event.target.value))}><MenuItem value="">未分配</MenuItem>{members.map((member) => <MenuItem key={member.userId} value={member.userId}>{member.name || member.email || member.userId}</MenuItem>)}</Select></FormControl>
          </Stack>
          <TextField size="small" label="标签" value={tags} onChange={(event) => setTags(event.target.value)} />
          <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap><Button variant="outlined" disabled={busy} onClick={() => void act(() => patchEngagementConversation(token, workspaceId, conversation.id, { expectedVersion: conversation.version, status, assignedUserId: assignee, tags: tags.split(',').map((item) => item.trim()).filter(Boolean) }))}>保存处理状态</Button><Button startIcon={<DoneAllIcon />} disabled={busy || conversation.unreadCount === 0} onClick={() => void act(() => markEngagementRead(token, workspaceId, conversation.id, conversation.lastSequence))}>标为已读</Button>{onCreateLead && <Button startIcon={<PersonAddAltOutlinedIcon />} disabled={busy} onClick={() => void act(onCreateLead)}>创建线索</Button>}</Stack>
        </Stack>}
        <Divider />
        <Stack spacing={1.25}>{detail.messages.map((message) => {
          const participant = detail.participants.find((item) => item.id === message.participantId);
          return <Box key={message.id} sx={{ alignSelf: message.direction === 'outbound' ? 'flex-end' : 'flex-start', width: 'min(88%, 440px)', border: 1, borderColor: 'divider', borderRadius: 1, p: 1.25, bgcolor: message.direction === 'outbound' ? 'action.selected' : 'background.paper' }}>
            <Stack direction="row" justifyContent="space-between" spacing={1}><Typography variant="caption" fontWeight={700}>{participant?.displayName || (message.direction === 'outbound' ? '运营人员' : '外部用户')}</Typography><Chip size="small" variant="outlined" label={deliveryStatusLabel(message.deliveryStatus)} /></Stack>
            <Typography sx={{ mt: 0.75, whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{message.body}</Typography><Typography variant="caption" color="text.secondary">{new Date(message.occurredAt).toLocaleString('zh-CN')}</Typography>
          </Box>;
        })}</Stack>
        {canMutate && <><Divider /><Stack spacing={1}>
          <TextField label="回复内容" multiline minRows={3} value={body} onChange={(event) => setBody(event.target.value)} />
          <Button variant="contained" startIcon={<SendIcon />} disabled={busy || !body.trim()} onClick={() => void act(async () => { await createEngagementReply(token, workspaceId, conversation.id, body, detail.messages.at(-1)?.id || ''); setBody(''); })}>{detail.replyMode === 'manual' ? '生成回复交接' : '提交回复'}</Button>
        </Stack></>}
        {manual && <Alert severity="info" action={<Button size="small" startIcon={<ContentCopyIcon />} onClick={() => void navigator.clipboard.writeText(detail.messages.find((item) => item.id === manual.outboundMessageId)?.body || '')}>复制</Button>}>待在平台后台回复</Alert>}
        {manual && canMutate && <Stack spacing={1}><TextField size="small" label="人工回复记录" value={evidenceNote} onChange={(event) => setEvidenceNote(event.target.value)} /><Button variant="outlined" disabled={busy || !evidenceNote.trim()} onClick={() => void act(() => confirmManualEngagementReply(token, workspaceId, manual.id, '', evidenceNote))}>确认已在平台回复</Button></Stack>}
        {detail.replies.length > 0 && <><Divider /><Typography fontWeight={700}>回复记录</Typography><Stack spacing={0.75}>{detail.replies.map((item) => <Stack key={item.id} direction="row" spacing={1} alignItems="center"><Chip size="small" label={item.mode === 'manual' ? '人工交接' : '连接器'} variant="outlined" /><Typography variant="body2">{deliveryStatusLabel(item.status)}</Typography><Typography variant="caption" color="text.secondary">{new Date(item.createdAt).toLocaleString('zh-CN')}</Typography></Stack>)}</Stack></>}
      </Stack>
      {loading && <Box sx={{ height: 3, bgcolor: 'primary.main' }} />}
    </Stack>
  </Drawer>;
}
