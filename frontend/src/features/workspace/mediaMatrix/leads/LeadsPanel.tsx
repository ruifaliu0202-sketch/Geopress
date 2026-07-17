import { useCallback, useEffect, useState } from 'react';
import {
  Alert, Box, Button, Chip, CircularProgress, FormControl, InputLabel, MenuItem, Select, Stack,
  Table, TableBody, TableCell, TableContainer, TableHead, TableRow, TextField, Typography,
} from '@mui/material';
import VisibilityOutlinedIcon from '@mui/icons-material/VisibilityOutlined';
import { fetchMediaAccountWorkspaceMembers } from '../../../../api';
import type { WorkspaceMember } from '../../../../types';
import { addLeadContact, addLeadFollowUp, completeLeadFollowUp, fetchLeadDetail, fetchLeads, patchLead, transitionLead } from './api';
import { leadNextStages, leadStageLabel, leadStages } from './model';
import type { LeadDetail, LeadStage } from './types';

export function LeadsPanel({ token, workspaceId, currentUserId, members: initialMembers = [] }: {
  token: string;
  workspaceId: string;
  currentUserId: string;
  members?: WorkspaceMember[];
}) {
  const [stage, setStage] = useState<LeadStage | ''>('');
  const [ownerFilter, setOwnerFilter] = useState('');
  const [items, setItems] = useState<LeadDetail['lead'][]>([]);
  const [members, setMembers] = useState<WorkspaceMember[]>(initialMembers);
  const [detail, setDetail] = useState<LeadDetail | null>(null);
  const [owner, setOwner] = useState('');
  const [followUpNote, setFollowUpNote] = useState('');
  const [followUpDueAt, setFollowUpDueAt] = useState('');
  const [contactKind, setContactKind] = useState('other');
  const [contactConsent, setContactConsent] = useState('unknown');
  const [maskedContact, setMaskedContact] = useState('');
  const [contactChannels, setContactChannels] = useState('');
  const [contactPurposes, setContactPurposes] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const canMutate = members.some((member) => member.userId === currentUserId && (member.role === 'owner' || member.role === 'admin'));
  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setItems((await fetchLeads(token, workspaceId, { stage: stage || undefined, ownerId: ownerFilter || undefined })).items);
    } catch (err) {
      setError(err instanceof Error ? err.message : '线索加载失败');
    } finally {
      setLoading(false);
    }
  }, [ownerFilter, stage, token, workspaceId]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => {
    if (initialMembers.length === 0) {
      void fetchMediaAccountWorkspaceMembers(token, workspaceId).then(setMembers).catch(() => undefined);
    }
  }, [initialMembers.length, token, workspaceId]);

  const open = async (id: string) => {
    try {
      const next = await fetchLeadDetail(token, workspaceId, id);
      setDetail(next);
      setOwner(next.lead.ownerUserId);
      setFollowUpNote('');
      setFollowUpDueAt('');
      setMaskedContact('');
      setContactKind('other');
      setContactConsent('unknown');
      setContactChannels('');
      setContactPurposes('');
    } catch (err) {
      setError(err instanceof Error ? err.message : '线索详情加载失败');
    }
  };

  const refreshDetail = async () => {
    if (detail) setDetail(await fetchLeadDetail(token, workspaceId, detail.lead.id));
    await load();
  };

  const advance = async (next: LeadStage) => {
    if (!detail || !canMutate) return;
    try {
      await transitionLead(token, workspaceId, detail.lead.id, next, detail.lead.version, next === 'converted' ? { confirmedBy: currentUserId, confirmedAt: new Date().toISOString() } : undefined);
      await refreshDetail();
    } catch (err) {
      setError(err instanceof Error ? err.message : '线索阶段更新失败');
    }
  };

  const saveOwner = async () => {
    if (!detail || !canMutate) return;
    try {
      await patchLead(token, workspaceId, detail.lead.id, { ownerUserId: owner, expectedVersion: detail.lead.version });
      await refreshDetail();
    } catch (err) {
      setError(err instanceof Error ? err.message : '负责人更新失败');
    }
  };

  const createFollowUp = async () => {
    if (!detail || !canMutate || !followUpDueAt || !followUpNote.trim()) return;
    try {
      await addLeadFollowUp(token, workspaceId, detail.lead.id, { ownerUserId: owner || undefined, followUpType: 'task', dueAt: new Date(followUpDueAt).toISOString(), note: followUpNote.trim() });
      setFollowUpNote('');
      setFollowUpDueAt('');
      await refreshDetail();
    } catch (err) {
      setError(err instanceof Error ? err.message : '跟进创建失败');
    }
  };

  const createContact = async () => {
    if (!detail || !canMutate || !maskedContact.trim()) return;
    try {
      await addLeadContact(token, workspaceId, detail.lead.id, {
        kind: contactKind,
        maskedValue: maskedContact.trim(),
        consentStatus: contactConsent,
        contactStatus: 'active',
        permittedChannels: contactChannels.split(',').map((item) => item.trim()).filter(Boolean),
        permittedPurposes: contactPurposes.split(',').map((item) => item.trim()).filter(Boolean),
      });
      setMaskedContact('');
      await refreshDetail();
    } catch (err) {
      setError(err instanceof Error ? err.message : '联系方式保存失败');
    }
  };

  return <Stack spacing={1.5}>
    <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} alignItems={{ xs: 'stretch', sm: 'center' }}>
      <FormControl size="small" sx={{ minWidth: 150 }}><InputLabel>阶段</InputLabel><Select label="阶段" value={stage} onChange={(event) => setStage(event.target.value as LeadStage | '')}><MenuItem value="">全部阶段</MenuItem>{leadStages.map((item) => <MenuItem key={item.value} value={item.value}>{item.label}</MenuItem>)}</Select></FormControl>
      <FormControl size="small" sx={{ minWidth: 170 }}><InputLabel>负责人</InputLabel><Select label="负责人" value={ownerFilter} onChange={(event) => setOwnerFilter(String(event.target.value))}><MenuItem value="">全部负责人</MenuItem>{members.map((member) => <MenuItem key={member.userId} value={member.userId}>{member.name || member.email || member.userId}</MenuItem>)}</Select></FormControl>
      <Typography variant="body2" color="text.secondary" sx={{ ml: { sm: 'auto' } }}>互动记录不会自动转为线索，必须由运营人员明确创建。</Typography>
    </Stack>
    {error && <Alert severity="warning">{error}</Alert>}
    {loading ? <Stack direction="row" spacing={1} alignItems="center" sx={{ minHeight: 72 }}><CircularProgress size={18} /><Typography color="text.secondary">正在加载线索</Typography></Stack> : items.length === 0 ? <Box sx={{ minHeight: 72, display: 'flex', alignItems: 'center', px: 2, border: '1px dashed', borderColor: 'divider', borderRadius: 1 }}><Typography color="text.secondary">当前还没有线索</Typography></Box> : <TableContainer sx={{ overflowX: 'auto' }}><Table sx={{ minWidth: 720 }}><TableHead><TableRow><TableCell>线索</TableCell><TableCell>阶段</TableCell><TableCell>负责人</TableCell><TableCell>更新时间</TableCell><TableCell align="right">操作</TableCell></TableRow></TableHead><TableBody>{items.map((item) => <TableRow key={item.id} hover><TableCell><Typography fontWeight={700}>{item.title || item.displayName || '未命名线索'}</Typography><Typography variant="caption" color="text.secondary">{item.company || item.displayName}</Typography></TableCell><TableCell><Chip size="small" variant="outlined" label={leadStageLabel(item.stage)} /></TableCell><TableCell>{members.find((member) => member.userId === item.ownerUserId)?.name || '未分配'}</TableCell><TableCell>{new Date(item.updatedAt).toLocaleString('zh-CN')}</TableCell><TableCell align="right"><Button size="small" startIcon={<VisibilityOutlinedIcon />} onClick={() => void open(item.id)}>详情</Button></TableCell></TableRow>)}</TableBody></Table></TableContainer>}
    {detail && <Box sx={{ position: 'fixed', inset: 0, zIndex: 1300, bgcolor: 'rgba(0,0,0,.28)', display: 'flex', justifyContent: 'flex-end' }} onClick={() => setDetail(null)}><Box sx={{ width: { xs: '100%', sm: 480 }, height: '100%', bgcolor: 'background.paper', p: 2, overflow: 'auto' }} onClick={(event) => event.stopPropagation()}><Stack spacing={2}><Stack direction="row" justifyContent="space-between"><Typography variant="h6">{detail.lead.title || detail.lead.displayName || '线索详情'}</Typography><Button onClick={() => setDetail(null)}>关闭</Button></Stack><Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap><Chip label={leadStageLabel(detail.lead.stage)} /><Chip variant="outlined" label={`版本 ${detail.lead.version}`} /></Stack><Typography variant="body2">来源：{detail.sources.map((source) => source.sourceType).join('、') || '未记录'}</Typography><Typography variant="body2">事件记录 {detail.events.length} 条，跟进 {detail.followUps.length} 条</Typography><Typography variant="body2">联系方式仅展示脱敏值：{detail.contacts.map((contact) => contact.maskedValue || contact.kind).join('、') || '暂无'}</Typography>{canMutate && <><Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}><FormControl size="small" fullWidth><InputLabel>负责人</InputLabel><Select label="负责人" value={owner} onChange={(event) => setOwner(String(event.target.value))}><MenuItem value="">未分配</MenuItem>{members.map((member) => <MenuItem key={member.userId} value={member.userId}>{member.name || member.email || member.userId}</MenuItem>)}</Select></FormControl><Button variant="outlined" onClick={() => void saveOwner()}>保存</Button></Stack><Stack spacing={1}><Typography variant="subtitle2">新增跟进</Typography><TextField size="small" type="datetime-local" label="截止时间" InputLabelProps={{ shrink: true }} value={followUpDueAt} onChange={(event) => setFollowUpDueAt(event.target.value)} /><TextField size="small" label="跟进备注" value={followUpNote} onChange={(event) => setFollowUpNote(event.target.value)} /><Button variant="outlined" disabled={!followUpDueAt || !followUpNote.trim()} onClick={() => void createFollowUp()}>创建跟进</Button></Stack><Stack spacing={1}><Typography variant="subtitle2">脱敏联系方式</Typography><Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}><FormControl size="small" fullWidth><InputLabel>类型</InputLabel><Select label="类型" value={contactKind} onChange={(event) => setContactKind(String(event.target.value))}><MenuItem value="platform_identity">平台身份</MenuItem><MenuItem value="email">邮箱</MenuItem><MenuItem value="phone">电话</MenuItem><MenuItem value="other">其他</MenuItem></Select></FormControl><FormControl size="small" fullWidth><InputLabel>同意状态</InputLabel><Select label="同意状态" value={contactConsent} onChange={(event) => setContactConsent(String(event.target.value))}><MenuItem value="unknown">未知</MenuItem><MenuItem value="granted">已同意</MenuItem><MenuItem value="denied">拒绝</MenuItem><MenuItem value="withdrawn">已撤回</MenuItem></Select></FormControl></Stack><TextField size="small" label="脱敏值" placeholder="例如：138****1234" value={maskedContact} onChange={(event) => setMaskedContact(event.target.value)} /><TextField size="small" label="允许渠道（逗号分隔）" value={contactChannels} onChange={(event) => setContactChannels(event.target.value)} /><TextField size="small" label="允许用途（逗号分隔）" value={contactPurposes} onChange={(event) => setContactPurposes(event.target.value)} /><Button variant="outlined" disabled={!maskedContact.trim()} onClick={() => void createContact()}>保存联系方式</Button></Stack></>}{detail.followUps.length > 0 && <Stack spacing={0.5}><Typography variant="subtitle2">跟进记录</Typography>{detail.followUps.map((followUp) => <Stack key={followUp.id} direction="row" spacing={1} alignItems="center"><Typography variant="body2" sx={{ flex: 1 }}>{followUp.note}</Typography><Chip size="small" label={followUp.status === 'completed' ? '已完成' : '待处理'} />{canMutate && followUp.status === 'pending' && <Button size="small" onClick={async () => { await completeLeadFollowUp(token, workspaceId, followUp.id, followUp.version, '已完成'); await refreshDetail(); }}>完成</Button>}</Stack>)}</Stack>}{detail.lead.stage === 'converted' && <Alert severity="success">已转化，证据：{JSON.stringify(detail.events.find((event) => event.eventType === 'stage_changed')?.afterState?.conversionEvidence || {})}</Alert>}{canMutate && leadNextStages(detail.lead.stage).length > 0 && <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>{leadNextStages(detail.lead.stage).map((next) => <Button key={next} size="small" variant="outlined" onClick={() => void advance(next)}>推进至{leadStageLabel(next)}</Button>)}</Stack>}</Stack></Box></Box>}
  </Stack>;
}
