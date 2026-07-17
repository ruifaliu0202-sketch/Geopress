import { useCallback, useEffect, useState } from 'react';
import {
  Alert, Box, Button, Chip, CircularProgress, FormControl, InputLabel, MenuItem, Select, Stack, Switch, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography,
} from '@mui/material';
import UploadFileIcon from '@mui/icons-material/UploadFile';
import VisibilityOutlinedIcon from '@mui/icons-material/VisibilityOutlined';
import { fetchMediaAccountWorkspaceMembers } from '../../../../api';
import type { MediaAccount, MediaPlatform, WorkspaceMember } from '../../../../types';
import { fetchEngagementConversations, fetchEngagementDetail } from './api';
import { deriveLead } from '../leads/api';
import { EngagementDetailDrawer } from './EngagementDetailDrawer';
import { EngagementImportDialog } from './EngagementImportDialog';
import { canOperateEngagement, engagementChannelLabel, engagementStatusLabel, engagementStatusOptions } from './model';
import type { EngagementChannel, EngagementDetail, EngagementPage, EngagementStatus } from './types';

const emptyPage: EngagementPage = { items: [], nextCursor: '', hasMore: false };

export function EngagementInboxPanel({ token, workspaceId, currentUserId, accounts, platforms }: {
  token: string; workspaceId: string; currentUserId: string; accounts: MediaAccount[]; platforms: MediaPlatform[];
}) {
  const [platformId, setPlatformId] = useState('');
  const [accountId, setAccountId] = useState('');
  const [channel, setChannel] = useState<EngagementChannel | ''>('');
  const [status, setStatus] = useState<EngagementStatus | ''>('open');
  const [unread, setUnread] = useState(false);
  const [page, setPage] = useState<EngagementPage>(emptyPage);
  const [members, setMembers] = useState<WorkspaceMember[]>([]);
  const [detail, setDetail] = useState<EngagementDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [importOpen, setImportOpen] = useState(false);

  const load = useCallback(async (cursor = '', append = false) => {
    if (append) setLoadingMore(true); else setLoading(true);
    setError(null);
    try {
      const response = await fetchEngagementConversations(token, workspaceId, { platformId: platformId || undefined, accountId: accountId || undefined, channel, status, unread: unread || undefined, cursor: cursor || undefined, limit: 20 });
      setPage((current) => append ? { ...response, items: [...current.items, ...response.items] } : response);
    } catch (err) { setError(err instanceof Error ? err.message : '互动记录加载失败'); }
    finally { setLoading(false); setLoadingMore(false); }
  }, [accountId, channel, platformId, status, token, unread, workspaceId]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => { void fetchMediaAccountWorkspaceMembers(token, workspaceId).then(setMembers).catch((err) => setError(err instanceof Error ? err.message : '成员加载失败')); }, [token, workspaceId]);

  const openDetail = async (id: string) => {
    setDetailLoading(true); setDetailError(null);
    try { setDetail(await fetchEngagementDetail(token, workspaceId, id)); }
    catch (err) { setDetailError(err instanceof Error ? err.message : '互动详情加载失败'); }
    finally { setDetailLoading(false); }
  };
  const refreshDetail = async () => {
    if (!detail) return;
    const [next] = await Promise.all([fetchEngagementDetail(token, workspaceId, detail.conversation.id), load()]);
    setDetail(next);
  };
  const role = members.find((member) => member.userId === currentUserId)?.role;
  const canMutate = canOperateEngagement(role);
  const filteredAccounts = accounts.filter((account) => !platformId || account.platformId === platformId);
  const createLeadFromDetail = async () => {
    if (!detail) return;
    const inbound = [...detail.messages].reverse().find((message) => message.direction === 'inbound');
    await deriveLead(token, workspaceId, {
      sourceType: inbound ? 'engagement_message' : 'engagement_conversation',
      conversationId: detail.conversation.id,
      messageId: inbound?.id,
      title: detail.conversation.externalConversationId || '互动线索',
      displayName: detail.participants.find((participant) => participant.role === 'external')?.displayName
        || detail.participants.find((participant) => participant.role === 'unknown')?.displayName,
    });
    await refreshDetail();
  };

  return <Stack spacing={2}>
    <Stack direction={{ xs: 'column', lg: 'row' }} spacing={1.5} justifyContent="space-between" alignItems={{ xs: 'stretch', lg: 'center' }}>
      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} flexWrap="wrap" useFlexGap>
        <FormControl size="small" sx={{ minWidth: 150 }}><InputLabel>平台</InputLabel><Select label="平台" value={platformId} onChange={(event) => { setPlatformId(String(event.target.value)); setAccountId(''); }}><MenuItem value="">全部平台</MenuItem>{platforms.filter((item) => item.enabled).map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl>
        <FormControl size="small" sx={{ minWidth: 170 }}><InputLabel>账号</InputLabel><Select label="账号" value={accountId} onChange={(event) => setAccountId(String(event.target.value))}><MenuItem value="">全部账号</MenuItem>{filteredAccounts.map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</Select></FormControl>
        <FormControl size="small" sx={{ minWidth: 130 }}><InputLabel>类型</InputLabel><Select label="类型" value={channel} onChange={(event) => setChannel(event.target.value as EngagementChannel | '')}><MenuItem value="">全部类型</MenuItem><MenuItem value="comment_thread">评论</MenuItem><MenuItem value="direct_message">私信</MenuItem></Select></FormControl>
        <FormControl size="small" sx={{ minWidth: 130 }}><InputLabel>状态</InputLabel><Select label="状态" value={status} onChange={(event) => setStatus(event.target.value as EngagementStatus | '')}>{engagementStatusOptions.map((item) => <MenuItem key={item.value || 'all'} value={item.value}>{item.label}</MenuItem>)}</Select></FormControl>
        <Stack direction="row" alignItems="center"><Switch checked={unread} onChange={(event) => setUnread(event.target.checked)} /><Typography variant="body2">仅未读</Typography></Stack>
      </Stack>
      {canMutate && <Button variant="outlined" startIcon={<UploadFileIcon />} onClick={() => setImportOpen(true)}>导入记录</Button>}
    </Stack>
    {error && <Alert severity="warning">{error}</Alert>}
    {loading ? <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 96 }}><CircularProgress size={20} /><Typography color="text.secondary">正在加载互动记录</Typography></Stack> : page.items.length === 0 ?
      <Box sx={{ minHeight: 96, display: 'flex', alignItems: 'center', px: 2, border: '1px dashed', borderColor: 'divider', borderRadius: 1 }}><Typography color="text.secondary">当前筛选下没有互动记录</Typography></Box> :
      <TableContainer sx={{ overflowX: 'auto' }}><Table sx={{ minWidth: 860 }}><TableHead><TableRow><TableCell>会话</TableCell><TableCell>平台 / 账号</TableCell><TableCell>状态</TableCell><TableCell>负责人</TableCell><TableCell>最近互动</TableCell><TableCell align="right">操作</TableCell></TableRow></TableHead><TableBody>{page.items.map((item) => <TableRow key={item.id} hover>
        <TableCell><Stack direction="row" spacing={1} alignItems="center"><Chip size="small" label={engagementChannelLabel(item.channel)} /><Box><Typography fontWeight={700}>{item.externalConversationId || item.sourceKey}</Typography><Stack direction="row" spacing={0.5} sx={{ mt: 0.5 }}>{item.unreadCount > 0 && <Chip size="small" color="warning" label={`未读 ${item.unreadCount}`} />}{item.tags.slice(0, 2).map((tag) => <Chip key={tag} size="small" variant="outlined" label={tag} />)}</Stack></Box></Stack></TableCell>
        <TableCell><Typography variant="body2">{platforms.find((platform) => platform.id === item.platformId)?.name || item.platformId}</Typography><Typography variant="caption" color="text.secondary">{accounts.find((account) => account.id === item.mediaAccountId)?.name || item.mediaAccountId}</Typography></TableCell>
        <TableCell><Chip size="small" variant="outlined" label={engagementStatusLabel(item.status)} /></TableCell><TableCell>{members.find((member) => member.userId === item.assignedUserId)?.name || '未分配'}</TableCell><TableCell>{new Date(item.lastMessageAt).toLocaleString('zh-CN')}</TableCell>
        <TableCell align="right"><Button size="small" startIcon={<VisibilityOutlinedIcon />} onClick={() => void openDetail(item.id)}>详情</Button></TableCell>
      </TableRow>)}</TableBody></Table></TableContainer>}
    {page.hasMore && <Button variant="outlined" disabled={loadingMore} onClick={() => void load(page.nextCursor, true)} sx={{ alignSelf: 'center' }}>{loadingMore ? '加载中' : '加载更多'}</Button>}
    <EngagementDetailDrawer detail={detail} token={token} workspaceId={workspaceId} members={members} canMutate={canMutate} loading={detailLoading} error={detailError} onClose={() => setDetail(null)} onChanged={refreshDetail} onCreateLead={canMutate ? createLeadFromDetail : undefined} />
    <EngagementImportDialog open={importOpen} token={token} workspaceId={workspaceId} accounts={accounts} onClose={() => setImportOpen(false)} onImported={() => { void load(); }} />
  </Stack>;
}
